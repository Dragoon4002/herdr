package pricebot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/snehendu098/herdr/internal/marketdata"
)

const (
	PRICE_DECIMALS = 8
	// The oracle reverts on a jump over 10%; staying under it keeps every post valid.
	MAX_STEP_BPS = 950
	BPS          = 10_000
	WEI_DECIMALS = 18
)

var (
	ErrUnknownSymbol = errors.New("pricebot: unknown symbol")
	ErrNoPrice       = errors.New("pricebot: no fresh hyperliquid price")
	priceScale       = new(big.Int).Exp(big.NewInt(10), big.NewInt(PRICE_DECIMALS), nil)
)

type HCSPublisher interface {
	Publish(ctx context.Context, topicID string, msg any) error
}

type NopPublisher struct{}

func (NopPublisher) Publish(context.Context, string, any) error { return nil }

type Chain interface {
	Price(ctx context.Context, asset common.Address) (*big.Int, error)
	SetPrices(ctx context.Context, assets []common.Address, prices []*big.Int) (Receipt, error)
}

type Receipt struct {
	TxHash string
	FeeWei *big.Int
}

type SyncResult struct {
	Tx      string            `json:"tx"`
	Prices  map[string]string `json:"prices"`
	Clamped []string          `json:"clamped,omitempty"`
	FeeHBAR string            `json:"fee_hbar"`
	At      time.Time         `json:"at"`
	feeWei  *big.Int
}

type Bot struct {
	Chain       Chain
	Prices      func(ctx context.Context, symbol string) (string, error)
	HCS         HCSPublisher
	Deployments marketdata.Deployments
	mu          sync.Mutex
	last        *SyncResult
	lastErr     string
	spentWei    *big.Int
	syncs       int
}

type update struct {
	symbol  string
	asset   common.Address
	px      *big.Int
	clamped bool
}

// Sync posts fresh Hyperliquid prices for the given symbols in one setPrices batch; empty means every known token.
func (b *Bot) Sync(ctx context.Context, symbols []string) (string, error) {
	res, err := b.SyncPrices(ctx, symbols)
	return res.Tx, err
}

func (b *Bot) SyncPrices(ctx context.Context, symbols []string) (SyncResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	res, err := b.sync(ctx, symbols)
	b.record(res, err)
	return res, err
}

func (b *Bot) sync(ctx context.Context, symbols []string) (SyncResult, error) {
	tokens, err := b.postable(symbols)
	if err != nil || len(tokens) == 0 {
		return SyncResult{Prices: map[string]string{}}, err
	}
	updates, err := b.plan(ctx, tokens)
	if err != nil {
		return SyncResult{}, err
	}
	receipt, err := b.Chain.SetPrices(ctx, addresses(updates), prices(updates))
	if err != nil {
		return SyncResult{}, fmt.Errorf("pricebot: setPrices: %w", err)
	}
	res := newResult(updates, receipt)
	slog.Info("pricebot: posted prices", "tx", res.Tx, "assets", len(updates), "fee_hbar", res.FeeHBAR, "clamped", res.Clamped)
	b.publish(ctx, res)
	return res, nil
}

// hUSDC is pinned to 1 by the oracle and tokens without a deployed address cannot be priced on-chain.
func (b *Bot) postable(symbols []string) ([]marketdata.HToken, error) {
	if len(symbols) == 0 {
		symbols = b.Deployments.Symbols()
	}
	var tokens []marketdata.HToken
	for _, symbol := range symbols {
		tok, ok := b.Deployments.Token(symbol)
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrUnknownSymbol, symbol)
		}
		if tok.Symbol != marketdata.HUSDC && marketdata.HasAddress(tok.Address) {
			tokens = append(tokens, tok)
		}
	}
	return tokens, nil
}

func (b *Bot) plan(ctx context.Context, tokens []marketdata.HToken) ([]update, error) {
	updates := make([]update, 0, len(tokens))
	for _, tok := range tokens {
		target, err := b.target(ctx, tok.Symbol)
		if err != nil {
			return nil, err
		}
		asset := common.HexToAddress(tok.Address)
		previous, err := b.Chain.Price(ctx, asset)
		if err != nil {
			return nil, fmt.Errorf("pricebot: oracle price %s: %w", tok.Symbol, err)
		}
		px, clamped := clampStep(target, previous)
		updates = append(updates, update{tok.Symbol, asset, px, clamped})
	}
	return updates, nil
}

func (b *Bot) target(ctx context.Context, symbol string) (*big.Int, error) {
	raw, err := b.Prices(ctx, symbol)
	if err != nil {
		return nil, fmt.Errorf("%w for %s: %v", ErrNoPrice, symbol, err)
	}
	px, err := toPrice8(raw)
	if err != nil {
		return nil, fmt.Errorf("%w for %s: %v", ErrNoPrice, symbol, err)
	}
	return px, nil
}

// A zero previous price has nothing to jump from, so the target goes through unclamped.
func clampStep(target, previous *big.Int) (*big.Int, bool) {
	if previous == nil || previous.Sign() == 0 {
		return target, false
	}
	step := new(big.Int).Div(new(big.Int).Mul(previous, big.NewInt(MAX_STEP_BPS)), big.NewInt(BPS))
	high, low := new(big.Int).Add(previous, step), new(big.Int).Sub(previous, step)
	switch {
	case target.Cmp(high) > 0:
		return high, true
	case target.Cmp(low) < 0:
		return low, true
	}
	return target, false
}

func toPrice8(decimal string) (*big.Int, error) {
	r, ok := new(big.Rat).SetString(decimal)
	if !ok || r.Sign() <= 0 {
		return nil, fmt.Errorf("bad price %q", decimal)
	}
	r.Mul(r, new(big.Rat).SetInt(priceScale))
	return new(big.Int).Quo(r.Num(), r.Denom()), nil
}

func formatUnits(v *big.Int, decimals int) string {
	s := new(big.Rat).SetFrac(v, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)).FloatString(decimals)
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

func addresses(updates []update) []common.Address {
	out := make([]common.Address, len(updates))
	for i, u := range updates {
		out[i] = u.asset
	}
	return out
}

func prices(updates []update) []*big.Int {
	out := make([]*big.Int, len(updates))
	for i, u := range updates {
		out[i] = u.px
	}
	return out
}

func newResult(updates []update, receipt Receipt) SyncResult {
	fee := feeOrZero(receipt.FeeWei)
	res := SyncResult{Tx: receipt.TxHash, Prices: map[string]string{}, FeeHBAR: formatUnits(fee, WEI_DECIMALS), At: time.Now().UTC(), feeWei: fee}
	for _, u := range updates {
		res.Prices[u.symbol] = formatUnits(u.px, PRICE_DECIMALS)
		if u.clamped {
			res.Clamped = append(res.Clamped, u.symbol)
		}
	}
	return res
}

func feeOrZero(fee *big.Int) *big.Int {
	if fee == nil {
		return new(big.Int)
	}
	return fee
}

type pxMessage struct {
	T   string            `json:"t"`
	V   int               `json:"v"`
	Src string            `json:"src"`
	TS  int64             `json:"ts"`
	Px  map[string]string `json:"px"`
	Tx  string            `json:"tx"`
}

// The oracle tx already landed; a failed HCS audit post is logged, not surfaced as a failed sync.
func (b *Bot) publish(ctx context.Context, res SyncResult) {
	topic := b.Deployments.PricesTopic
	if topic == "" || b.HCS == nil {
		return
	}
	msg := pxMessage{"px", 1, marketdata.VenueHyperliquid, res.At.Unix(), res.Prices, res.Tx}
	if err := b.HCS.Publish(ctx, topic, msg); err != nil {
		slog.Warn("pricebot: hcs publish failed", "topic", topic, "err", err)
	}
}

func (b *Bot) record(res SyncResult, err error) {
	if err != nil {
		b.lastErr = err.Error()
		return
	}
	if res.Tx == "" {
		return
	}
	b.last, b.lastErr, b.syncs = &res, "", b.syncs+1
	b.spentWei = new(big.Int).Add(feeOrZero(b.spentWei), res.feeWei)
}
