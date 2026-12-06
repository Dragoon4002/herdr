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

// actionFor maps a PM verdict to an executor Action; nil means nothing to propose.
func (p *Pipeline) actionFor(ctx context.Context, v committee.Verdict, s Snapshot, stop string) *svc.Action {
	usd := parseFloat(v.SizeUSD)
	if usd <= 0 || (!isBuy(v.Verdict) && !isSell(v.Verdict)) {
		return nil
	}
	a := &svc.Action{Type: "swap", Venue: "saucerswap", Stop: stop, Target: v.Target, Source: SOURCE_COMMITTEE}
	if s.Kind == KindStock {
		a.Type, a.Venue = "stock_swap", "sodax"
	}
	if isBuy(v.Verdict) {
		a.AssetIn, a.AssetOut, a.Decimals = QUOTE_ASSET, s.Asset, USDC_DECIMALS
		a.Amount = units(usd, USDC_DECIMALS)
		return a
	}
	decimals := p.decimals(ctx, s.Asset)
	a.AssetIn, a.AssetOut, a.Decimals = s.Asset, QUOTE_ASSET, decimals
	a.Amount = units(usd/s.lastClose(), decimals)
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
