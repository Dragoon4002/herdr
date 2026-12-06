package orchestrator

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/snehendu098/herdr/internal/money"
	"github.com/snehendu098/herdr/internal/orchestrator/committee"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

const (
	USDC_DECIMALS    = 6
	DEFAULT_DECIMALS = 8
)

func isBuy(verdict string) bool  { return verdict == "Buy" || verdict == "Overweight" }
func isSell(verdict string) bool { return verdict == "Sell" || verdict == "Underweight" }

// actionFor maps a PM verdict to an executor Action sized by the fund mandate; nil means nothing to propose.
func (p *Pipeline) actionFor(ctx context.Context, v committee.Verdict, s Snapshot, fund fundState, px float64) *svc.Action {
	if !isBuy(v.Verdict) && !isSell(v.Verdict) {
		return nil
	}
	usd := fund.size(s.Asset, v.Verdict, parseFloat(v.SizeUSD))
	if usd <= 0 || px <= 0 {
		return nil
	}
	if isHToken(s.Asset) {
		return hTokenAction(v.Verdict, s.Asset, usd, px)
	}
	return p.legacyAction(ctx, v.Verdict, s, usd, px)
}

// hTokenAction trades against hUSDC on the Herdr venue, which fills at the oracle price.
func hTokenAction(verdict, asset string, usd, px float64) *svc.Action {
	a := &svc.Action{Type: "swap", Venue: FUND_VENUE, Source: SOURCE_COMMITTEE}
	if isBuy(verdict) {
		a.AssetIn, a.AssetOut, a.Decimals, a.Amount = FUND_CASH, asset, FUND_CASH_DECIMALS, units(usd, FUND_CASH_DECIMALS)
		return a
	}
	a.AssetIn, a.AssetOut, a.Decimals, a.Amount = asset, FUND_CASH, HTOKEN_DECIMALS, units(usd/px, HTOKEN_DECIMALS)
	return a
}

func (p *Pipeline) legacyAction(ctx context.Context, verdict string, s Snapshot, usd, px float64) *svc.Action {
	a := &svc.Action{Type: "swap", Venue: "saucerswap", Source: SOURCE_COMMITTEE}
	if s.Kind == KindStock {
		a.Type, a.Venue = "stock_swap", "sodax"
	}
	if isBuy(verdict) {
		a.AssetIn, a.AssetOut, a.Decimals, a.Amount = QUOTE_ASSET, s.Asset, USDC_DECIMALS, units(usd, USDC_DECIMALS)
		return a
	}
	decimals := p.decimals(ctx, s.Asset)
	a.AssetIn, a.AssetOut, a.Decimals, a.Amount = s.Asset, QUOTE_ASSET, decimals, units(usd/px, decimals)
	return a
}

func units(amount float64, decimals int) string {
	parsed, err := money.Parse(strconv.FormatFloat(amount, 'f', decimals, 64), uint8(decimals))
	if err != nil {
		return ""
	}
	return parsed.Units().String()
}

func (p *Pipeline) decimals(ctx context.Context, asset string) int {
	raw := p.optional(ctx, "/sodax/tokens", nil)
	var catalog struct {
		Tokens []struct {
			Symbol   string `json:"symbol"`
			Decimals int    `json:"decimals"`
		} `json:"tokens"`
	}
	if json.Unmarshal(raw, &catalog) != nil {
		return DEFAULT_DECIMALS
	}
	for _, t := range catalog.Tokens {
		if t.Symbol == asset {
			return t.Decimals
		}
	}
	return DEFAULT_DECIMALS
}
