package marketdata

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/sodax"
)

const (
	HUB_USDC             = "USDC"
	HUB_HBAR             = "HBAR"
	PROBE_CONCURRENCY    = 2
	MINIMUM_RETRY_FACTOR = 10
	RATE_LIMIT_RETRIES   = 5
	CATALOG_REFRESH      = 24 * time.Hour
	StatusOK             = "ok"
	StatusNoPath         = "no_path"
	StatusError          = "error"
)

var hubs = []string{HUB_USDC, HUB_HBAR}

type Catalog struct {
	Sodax      *sodax.Client
	DB         *pgxpool.Pool
	Limiter    redisx.RateLimiter
	RetryDelay time.Duration
}

type pair struct{ Base, Quote string }

type probeResult struct {
	pair
	Status    string
	AmountOut string
	Error     string
	// Outages (429s, 5xx, timeouts) say nothing about the pair, so they never overwrite its status.
	Transient bool
}

// Probes run in two waves: 1 USDC buys of every token first, so their outputs size the reverse probes at ~1 USDC.
func (c *Catalog) Refresh(ctx context.Context) error {
	tokens, err := c.Sodax.HederaTokens(ctx)
	if err != nil {
		return err
	}
	if err := upsertTokens(ctx, c.DB, tokens); err != nil {
		return err
	}
	bySymbol := map[string]sodax.Token{}
	for _, tok := range tokens {
		bySymbol[tok.Symbol] = tok
	}
	fromUSDC, rest := splitBySource(candidatePairs(tokens), HUB_USDC)
	oneUSDC := oneUnit(bySymbol[HUB_USDC])
	first := c.probeAll(ctx, fromUSDC, bySymbol, func(string) *big.Int { return oneUSDC })
	notional := usdNotionals(first, bySymbol)
	second := c.probeAll(ctx, rest, bySymbol, notional)
	return savePairResults(ctx, c.DB, append(first, second...))
}

func candidatePairs(tokens []sodax.Token) []pair {
	var pairs []pair
	for _, tok := range tokens {
		if isHub(tok.Symbol) {
			continue
		}
		for _, hub := range hubs {
			pairs = append(pairs, pair{hub, tok.Symbol}, pair{tok.Symbol, hub})
		}
	}
	return append(pairs, pair{HUB_USDC, HUB_HBAR}, pair{HUB_HBAR, HUB_USDC})
}

func isHub(symbol string) bool { return symbol == HUB_USDC || symbol == HUB_HBAR }

func splitBySource(pairs []pair, source string) (matching, rest []pair) {
	for _, p := range pairs {
		if p.Base == source {
			matching = append(matching, p)
			continue
		}
		rest = append(rest, p)
	}
	return matching, rest
}

func oneUnit(tok sodax.Token) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(tok.Decimals)), nil)
}

func usdNotionals(fromUSDC []probeResult, bySymbol map[string]sodax.Token) func(string) *big.Int {
	bought := map[string]*big.Int{}
	for _, r := range fromUSDC {
		if amount, ok := new(big.Int).SetString(r.AmountOut, 10); ok && r.Status == StatusOK && amount.Sign() > 0 {
			bought[r.Quote] = amount
		}
	}
	return func(symbol string) *big.Int {
		if amount, ok := bought[symbol]; ok {
			return amount
		}
		return oneUnit(bySymbol[symbol])
	}
}

func (c *Catalog) probeAll(ctx context.Context, pairs []pair, bySymbol map[string]sodax.Token, amountFor func(string) *big.Int) []probeResult {
	results := make([]probeResult, len(pairs))
	slots := make(chan struct{}, PROBE_CONCURRENCY)
	var wg sync.WaitGroup
	for i, p := range pairs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			results[i] = c.probe(ctx, p, bySymbol, amountFor(p.Base))
		}()
	}
	wg.Wait()
	return results
}

func (c *Catalog) probe(ctx context.Context, p pair, bySymbol map[string]sodax.Token, amount *big.Int) probeResult {
	src, dst := bySymbol[p.Base].Address, bySymbol[p.Quote].Address
	out, err := c.quote(ctx, src, dst, amount)
	if isBelowMinimum(err) {
		out, err = c.quote(ctx, src, dst, new(big.Int).Mul(amount, big.NewInt(MINIMUM_RETRY_FACTOR)))
	}
	switch {
	case err == nil:
		return probeResult{pair: p, Status: StatusOK, AmountOut: out}
	case errors.Is(err, sodax.ErrNoPath):
		return probeResult{pair: p, Status: StatusNoPath, Error: err.Error()}
	case errors.Is(err, sodax.ErrBadRequest):
		return probeResult{pair: p, Status: StatusError, Error: err.Error()}
	}
	return probeResult{pair: p, Transient: true, Error: err.Error()}
}

func isBelowMinimum(err error) bool {
	if !errors.Is(err, sodax.ErrBadRequest) {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "minimum") || strings.Contains(message, "too low")
}

// The shared Redis window keeps every replica under the provider's limit; 429s still back off.
func (c *Catalog) quote(ctx context.Context, src, dst string, amount *big.Int) (string, error) {
	var err error
	for attempt := 0; attempt < RATE_LIMIT_RETRIES; attempt++ {
		if err = c.waitTurn(ctx); err != nil {
			return "", err
		}
		var out string
		out, err = c.Sodax.Quote(ctx, src, dst, amount.String())
		if !errors.Is(err, sodax.ErrRateLimited) {
			return out, err
		}
		if err = sleep(ctx, c.RetryDelay<<attempt); err != nil {
			return "", err
		}
	}
	return "", sodax.ErrRateLimited
}

func (c *Catalog) waitTurn(ctx context.Context) error {
	for {
		allowed, err := c.Limiter.Allow(ctx)
		if err != nil || allowed {
			return err
		}
		if err := sleep(ctx, c.RetryDelay); err != nil {
			return err
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
