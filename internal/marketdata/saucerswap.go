package marketdata

import (
	"context"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/snehendu098/herdr/internal/redisx"
)

const (
	SAUCERSWAP_CACHE_TTL = 15 * time.Second
	FEE_UNITS_PER_BPS    = 100
	Q96_BITS             = 96
	PX_PRECISION         = 10
	HEDERA_ID_PREFIX     = "0.0."
	UINT256_BITS         = 256
)

type Quote struct {
	Venue       string `json:"venue"`
	In          string `json:"in"`
	Out         string `json:"out"`
	AmountIn    string `json:"amount_in"`
	AmountOut   string `json:"amount_out"`
	DecimalsOut uint8  `json:"decimals_out"`
	freshness
}

type Pool struct {
	Venue     string `json:"venue"`
	FeeBps    int    `json:"fee_bps"`
	Liquidity string `json:"liquidity"`
	Px        string `json:"px"`
}

type ssToken struct {
	ID        string  `json:"id"`
	Symbol    string  `json:"symbol"`
	Decimals  uint8   `json:"decimals"`
	PriceUsd  float64 `json:"priceUsd"`
	InV2Pools bool    `json:"inV2Pools"`
}

type ssPool struct {
	TokenA       ssToken `json:"tokenA"`
	TokenB       ssToken `json:"tokenB"`
	Fee          int     `json:"fee"`
	Liquidity    string  `json:"liquidity"`
	SqrtRatioX96 string  `json:"sqrtRatioX96"`
}

type SaucerSwap struct {
	URL    string
	APIKey string
	HTTP   *http.Client
	Quoter *Quoter
	tokens cached[[]ssToken]
	pools  cached[[]ssPool]
}

type cached[T any] struct {
	mu    sync.Mutex
	value T
	at    time.Time
}

func (c *cached[T]) get(ttl time.Duration, load func() (T, error)) (T, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && time.Since(c.at) < ttl {
		return c.value, nil
	}
	value, err := load()
	if err != nil {
		return value, err
	}
	c.value, c.at = value, time.Now()
	return value, nil
}

func (s *SaucerSwap) fetch(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+path, nil)
	if err != nil {
		return err
	}
	if s.APIKey != "" {
		req.Header.Set("x-api-key", s.APIKey)
	}
	if err := doJSON(s.HTTP, req, out); err != nil {
		return fmt.Errorf("saucerswap: %w", err)
	}
	return nil
}

func (s *SaucerSwap) allTokens(ctx context.Context) ([]ssToken, error) {
	return s.tokens.get(SAUCERSWAP_CACHE_TTL, func() (tokens []ssToken, err error) {
		return tokens, s.fetch(ctx, "/tokens", &tokens)
	})
}

func (s *SaucerSwap) allPools(ctx context.Context) ([]ssPool, error) {
	return s.pools.get(SAUCERSWAP_CACHE_TTL, func() (pools []ssPool, err error) {
		return pools, s.fetch(ctx, "/v2/pools", &pools)
	})
}

// Symbols repeat (old and new WHBAR are both "HBAR"); the one with V2 pools is canonical.
func (s *SaucerSwap) token(ctx context.Context, symbol string) (ssToken, error) {
	tokens, err := s.allTokens(ctx)
	if err != nil {
		return ssToken{}, err
	}
	var match *ssToken
	for i := range tokens {
		if tokens[i].Symbol == symbol && (match == nil || tokens[i].InV2Pools) {
			match = &tokens[i]
		}
	}
	if match == nil {
		return ssToken{}, fmt.Errorf("%w: saucerswap has no token %s", errUnsupportedPair, symbol)
	}
	return *match, nil
}

func (s *SaucerSwap) Ticks(ctx context.Context, assets []string) ([]redisx.Tick, error) {
	now := time.Now().UTC()
	var ticks []redisx.Tick
	for _, asset := range assets {
		tok, err := s.token(ctx, asset)
		if err != nil || tok.PriceUsd <= 0 {
			continue
		}
		px := strconv.FormatFloat(tok.PriceUsd, 'f', -1, 64)
		ticks = append(ticks, redisx.Tick{Asset: asset, Venue: VenueSaucerSwap, Px: px, TS: now, Src: SRC_REST})
	}
	return ticks, nil
}

func (s *SaucerSwap) PoolsFor(ctx context.Context, base, quote string) ([]Pool, error) {
	pools, err := s.allPools(ctx)
	if err != nil {
		return nil, err
	}
	var out []Pool
	for _, p := range pools {
		isForward := p.TokenA.Symbol == base && p.TokenB.Symbol == quote
		isReverse := p.TokenA.Symbol == quote && p.TokenB.Symbol == base
		if isForward || isReverse {
			out = append(out, Pool{VenueSaucerSwap, p.Fee / FEE_UNITS_PER_BPS, p.Liquidity, poolPrice(p, isForward)})
		}
	}
	return out, nil
}

// sqrtRatioX96 encodes sqrt(tokenB/tokenA) in raw units; rescale by decimals for a human price of A in B.
func poolPrice(p ssPool, baseIsA bool) string {
	sqrt, ok := new(big.Float).SetString(p.SqrtRatioX96)
	if !ok {
		return ""
	}
	sqrt.Quo(sqrt, new(big.Float).SetMantExp(big.NewFloat(1), Q96_BITS))
	price := new(big.Float).Mul(sqrt, sqrt)
	price.Mul(price, pow10(int(p.TokenA.Decimals)-int(p.TokenB.Decimals)))
	if !baseIsA && price.Sign() > 0 {
		price.Quo(big.NewFloat(1), price)
	}
	return price.Text('g', PX_PRECISION)
}

func pow10(exp int) *big.Float {
	scale := new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs(exp))), nil))
	if exp < 0 {
		return new(big.Float).Quo(big.NewFloat(1), scale)
	}
	return scale
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Best output across the fee tiers that actually have a pool for the pair.
func (s *SaucerSwap) Quote(ctx context.Context, in, out, amount string) (Quote, error) {
	amountIn, err := parseAmount(amount)
	if err != nil {
		return Quote{}, err
	}
	tokIn, err := s.token(ctx, in)
	if err != nil {
		return Quote{}, err
	}
	tokOut, err := s.token(ctx, out)
	if err != nil {
		return Quote{}, err
	}
	best, err := s.bestOutput(ctx, tokIn, tokOut, amountIn)
	if err != nil {
		return Quote{}, err
	}
	fresh := freshness{Source: VenueSaucerSwap, TS: time.Now().UTC()}
	return Quote{VenueSaucerSwap, in, out, amount, best.String(), tokOut.Decimals, fresh}, nil
}

func (s *SaucerSwap) bestOutput(ctx context.Context, in, out ssToken, amountIn *big.Int) (*big.Int, error) {
	pools, err := s.PoolsFor(ctx, in.Symbol, out.Symbol)
	if err != nil {
		return nil, err
	}
	var best *big.Int
	lastErr := fmt.Errorf("saucerswap: no pool for %s-%s", in.Symbol, out.Symbol)
	for _, pool := range pools {
		got, err := s.Quoter.QuoteExactInputSingle(ctx, evmAddress(in.ID), evmAddress(out.ID), amountIn, pool.FeeBps*FEE_UNITS_PER_BPS)
		if err != nil {
			lastErr = err
			continue
		}
		if best == nil || got.Cmp(best) > 0 {
			best = got
		}
	}
	if best == nil {
		return nil, lastErr
	}
	return best, nil
}

func evmAddress(hederaID string) string {
	num, _ := strconv.ParseUint(strings.TrimPrefix(hederaID, HEDERA_ID_PREFIX), 10, 64)
	return fmt.Sprintf("0x%040x", num)
}

func parseAmount(amount string) (*big.Int, error) {
	n, ok := new(big.Int).SetString(amount, 10)
	if !ok || n.Sign() <= 0 || n.BitLen() > UINT256_BITS {
		return nil, fmt.Errorf("%w: %q", errBadAmount, amount)
	}
	return n, nil
}
