package engine

import (
	"context"
	"math/big"
	"slices"
	"strings"

	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/money"
)

type snapshot struct {
	input  riskgate.Input
	mode   trade.Mode
	limits policy.Limits
	prices *priceCache
}

type priceCache struct {
	ctx    context.Context
	src    PriceSource
	venues []string
	seen   map[string]riskgate.Price
}

func (c *priceCache) get(asset string) riskgate.Price {
	if trade.IsStable(asset) {
		return riskgate.Price{Px: big.NewRat(1, 1)}
	}
	if p, ok := c.seen[asset]; ok {
		return p
	}
	p := c.src.Price(c.ctx, asset, c.venues)
	c.seen[asset] = p
	return p
}

func (c *priceCache) fn(asset string) (*big.Rat, bool) {
	p := c.get(asset)
	return p.Px, p.Px != nil && !p.Stale
}

func (e *Engine) priceCache(ctx context.Context, venue string) *priceCache {
	venues := append([]string{venue}, e.Cfg.PriceVenues...)
	return &priceCache{ctx: ctx, src: e.Prices, venues: slices.Compact(venues), seen: map[string]riskgate.Price{}}
}

func (e *Engine) snapshot(ctx context.Context, a trade.Action, approved bool) (snapshot, error) {
	snap := snapshot{prices: e.priceCache(ctx, a.Venue)}
	if err := e.loadPolicy(ctx, &snap); err != nil {
		return snapshot{}, err
	}
	port, err := e.portfolioState(ctx, snap.mode, snap.prices)
	if err != nil {
		return snapshot{}, err
	}
	recent, err := ledger.RecentDenials(ctx, e.DB, e.Now().Add(-snap.limits.Cooldown))
	if err != nil {
		return snapshot{}, err
	}
	snap.input.Action, snap.input.Approved, snap.input.Portfolio, snap.input.Recent = a, approved, port, recent
	snap.input.Prices = map[string]riskgate.Price{a.AssetIn: snap.prices.get(a.AssetIn), a.AssetOut: snap.prices.get(a.AssetOut)}
	snap.input.Oracle = e.oracle(ctx, a.TradedAsset())
	snap.input.QuoteOut = e.quote(ctx, a)
	snap.input.Now = e.Now()
	return snap, e.venueState(ctx, a, &snap)
}

func (e *Engine) venueState(ctx context.Context, a trade.Action, snap *snapshot) error {
	var err error
	if snap.input.PairSupported, err = e.pairSupported(ctx, a, snap.mode); err != nil {
		return err
	}
	snap.input.SODAXKeyMissing, err = e.sodaxKeyMissing(ctx, a, snap.mode)
	snap.input.StockMarketOpen = a.IsStockType() && e.stockMarketOpen(ctx)
	return err
}

func (e *Engine) stockMarketOpen(ctx context.Context) bool {
	if e.StockMarketOpen == nil {
		return false
	}
	open, err := e.StockMarketOpen(ctx)
	return err == nil && open
}

func (e *Engine) sodaxKeyMissing(ctx context.Context, a trade.Action, mode trade.Mode) (bool, error) {
	if mode != trade.Live || a.Venue != trade.VenueSodax || e.SODAXKey == nil {
		return false, nil
	}
	key, err := e.SODAXKey(ctx)
	return key == "", err
}

func (e *Engine) loadPolicy(ctx context.Context, snap *snapshot) error {
	var err error
	if snap.limits, err = policy.LoadLimits(ctx, e.DB); err != nil {
		return err
	}
	if snap.mode, err = policy.CurrentMode(ctx, e.DB); err != nil {
		return err
	}
	snap.input.Limits, snap.input.Mode = snap.limits, snap.mode
	snap.input.Paused, err = policy.Paused(ctx, e.DB)
	return err
}

func (e *Engine) portfolioState(ctx context.Context, mode trade.Mode, prices *priceCache) (riskgate.Portfolio, error) {
	positions, err := e.positions(ctx, mode)
	if err != nil {
		return riskgate.Portfolio{}, err
	}
	equity := ledger.Equity(positions, prices.fn)
	peak, err := policy.RecordEquity(ctx, e.DB, mode, equity)
	if err != nil {
		return riskgate.Portfolio{}, err
	}
	spent, err := ledger.SpentToday(ctx, e.DB, mode, e.Now(), prices.fn)
	return riskgate.Portfolio{Equity: equity, Peak: peak, SpentToday: spent, Holdings: holdingsOf(positions)}, err
}

// Live holdings come from the chain (mirror node); the ledger only contributes average cost.
func (e *Engine) positions(ctx context.Context, mode trade.Mode) ([]ledger.Position, error) {
	booked, err := ledger.Positions(ctx, e.DB, mode)
	if err != nil || mode == trade.Paper {
		return booked, err
	}
	if e.Live == nil {
		return nil, ErrLiveUnavailable
	}
	onchain, err := e.Live.Balances(ctx)
	if err != nil {
		return nil, err
	}
	return mergeAvgCost(onchain, booked), nil
}

func mergeAvgCost(onchain map[string]money.Amount, booked []ledger.Position) []ledger.Position {
	avg := map[string]string{}
	for _, p := range booked {
		avg[p.Asset] = p.AvgCost
	}
	merged := make([]ledger.Position, 0, len(onchain))
	for asset, amount := range onchain {
		cost := avg[asset]
		if cost == "" {
			cost = "0"
		}
		merged = append(merged, ledger.Position{Asset: asset, Mode: trade.Live, Qty: amount.Units().String(),
			Decimals: int16(amount.Decimals()), AvgCost: cost})
	}
	slices.SortFunc(merged, func(a, b ledger.Position) int { return strings.Compare(a.Asset, b.Asset) })
	return merged
}

func holdingsOf(positions []ledger.Position) map[string]money.Amount {
	holdings := make(map[string]money.Amount, len(positions))
	for _, p := range positions {
		holdings[p.Asset] = p.Amount()
	}
	return holdings
}

func (e *Engine) oracle(ctx context.Context, asset string) map[string]*big.Rat {
	if len(e.Cfg.OracleVenues) == 0 || trade.IsStable(asset) {
		return nil
	}
	ref := e.Prices.Price(ctx, asset, e.Cfg.OracleVenues)
	if ref.Stale || ref.Px == nil {
		return nil
	}
	return map[string]*big.Rat{asset: ref.Px}
}

func (e *Engine) quote(ctx context.Context, a trade.Action) *money.Amount {
	if e.Quotes == nil || a.IsLimit() {
		return nil
	}
	out, err := e.Quotes.QuoteOut(ctx, a)
	if err != nil {
		return nil
	}
	return out
}

func (e *Engine) pairSupported(ctx context.Context, a trade.Action, mode trade.Mode) (bool, error) {
	if a.IsLimit() && (mode == trade.Live || !hasStableLeg(a)) {
		return false, nil
	}
	reg, err := tokens.Load(ctx, e.DB)
	if err != nil || reg.IsStock(a.AssetIn) && reg.IsStock(a.AssetOut) {
		return false, err
	}
	switch a.Venue {
	case trade.VenueSaucerSwap:
		pinned := tokens.SaucerSwap()
		_, okIn := pinned[a.AssetIn]
		_, okOut := pinned[a.AssetOut]
		return okIn && okOut && !a.IsStockType(), nil
	case trade.VenueSodax:
		return e.sodaxPairOK(ctx, a.AssetIn, a.AssetOut)
	case trade.VenueHerdr:
		return slices.Contains(e.Cfg.FundAssets, a.AssetIn) && slices.Contains(e.Cfg.FundAssets, a.AssetOut), nil
	}
	return false, nil
}

func hasStableLeg(a trade.Action) bool {
	return trade.IsStable(a.AssetIn) || trade.IsStable(a.AssetOut)
}

// sodax_pairs holds only Hedera tokens, so an ok row means both legs are routable.
func (e *Engine) sodaxPairOK(ctx context.Context, in, out string) (bool, error) {
	var ok bool
	err := e.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM market.sodax_pairs
		WHERE status = 'ok' AND ((base = $1 AND quote = $2) OR (base = $2 AND quote = $1)))`, in, out).Scan(&ok)
	return ok, err
}
