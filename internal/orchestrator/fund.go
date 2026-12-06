package orchestrator

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

const (
	FUND_CASH          = "hUSDC"
	FUND_CASH_DECIMALS = 6
	HTOKEN_DECIMALS    = 18
	FUND_VENUE         = "herdr"
	HTOKEN_PREFIX      = "h"

	DEFAULT_TRADE_BPS     = 500
	DEFAULT_MAX_TRADE_BPS = 2000
	MAX_ASSET_WEIGHT_PCT  = 30
	BPS                   = 10000
)

// H_TOKEN_KINDS maps the fund universe to committee kinds; indices debate like stocks.
var H_TOKEN_KINDS = map[string]string{
	"hHBAR": KindCrypto, "hBTC": KindCrypto, "hETH": KindCrypto, "hSOL": KindCrypto,
	"hNVDA": KindStock, "hAAPL": KindStock, "hTSLA": KindStock, "hMSFT": KindStock, "hGOOGL": KindStock, "hAMZN": KindStock,
	"hSP500": KindStock, "hNDX": KindStock,
}

type FundReader interface {
	Fund(ctx context.Context) (svc.Fund, error)
}

func isHToken(asset string) bool {
	_, ok := H_TOKEN_KINDS[asset]
	return ok
}

// Stocks only have h-token feeds, so a bare ticker like NVDA would find no candles; crypto tickers keep their Binance feeds.
func fundAsset(asset string) string {
	if H_TOKEN_KINDS[HTOKEN_PREFIX+asset] == KindStock {
		return HTOKEN_PREFIX + asset
	}
	return asset
}

func kindOf(asset, asked string) string {
	if asked != "" {
		return asked
	}
	return orDefault(H_TOKEN_KINDS[asset], KindCrypto)
}

// fundState is the vault as the executor reports it; ok=false keeps the pre-fund sizing.
type fundState struct {
	fund svc.Fund
	ok   bool
}

func (p *Pipeline) fundState(ctx context.Context) fundState {
	if p.Fund == nil {
		return fundState{}
	}
	f, err := p.Fund.Fund(ctx)
	return fundState{fund: f, ok: err == nil && f.NavUSD > 0}
}

// size turns the PM's notional into one the mandate allows: default 5% of NAV, capped by max trade, cash and holding.
func (s fundState) size(asset, verdict string, proposed float64) float64 {
	if !s.ok {
		return proposed
	}
	if len(s.fund.AllowedAssets) > 0 && !slices.Contains(s.fund.AllowedAssets, asset) {
		return 0
	}
	nav := float64(s.fund.NavUSD)
	if proposed <= 0 {
		proposed = nav * DEFAULT_TRADE_BPS / BPS
	}
	size := min(proposed, nav*float64(s.maxTradeBps())/BPS)
	if isBuy(verdict) {
		return min(size, s.fund.Value(FUND_CASH))
	}
	return min(size, s.fund.Value(asset))
}

func (s fundState) maxTradeBps() int {
	if s.fund.MaxTradeBps <= 0 {
		return DEFAULT_MAX_TRADE_BPS
	}
	return s.fund.MaxTradeBps
}

// fundContext is what the trader, risk team and PM see instead of a raw portfolio dump.
func fundContext(f svc.Fund, asset string) string {
	s, nav := fundState{fund: f, ok: true}, float64(f.NavUSD)
	maxBps := s.maxTradeBps()
	var b strings.Builder
	fmt.Fprintf(&b, "You manage investors' money in the Herdr fund vault (NAV %s). Capital preservation comes first; investors can exit at any time.\n", usd(nav))
	fmt.Fprintf(&b, "Mandate: allowed assets %s; max trade %d%% of NAV (%s) per decision; default size %d%% of NAV (%s); keep any single risk asset under %d%% of NAV.\n",
		orDefault(strings.Join(f.Allowed(), ", "), "every fund h-token"), maxBps/100, usd(nav*float64(maxBps)/BPS), DEFAULT_TRADE_BPS/100, usd(nav*DEFAULT_TRADE_BPS/BPS), MAX_ASSET_WEIGHT_PCT)
	fmt.Fprintf(&b, "Holdings: %s.\n", holdingsLine(f.Holdings, nav))
	fmt.Fprintf(&b, "Cash: %.1f%% of NAV. %s weight now: %.1f%% (%s).", pct(f.Value(FUND_CASH), nav), asset, pct(f.Value(asset), nav), usd(f.Value(asset)))
	return b.String()
}

func holdingsLine(holdings []svc.Holding, nav float64) string {
	parts := []string{}
	for _, h := range holdings {
		value := float64(h.ValueUSD)
		if value <= 0 {
			continue
		}
		if h.Symbol == FUND_CASH {
			parts = append(parts, fmt.Sprintf("%s %s (%.1f%%)", h.Symbol, usd(value), pct(value, nav)))
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %s = %s (%.1f%%)", h.Symbol, h.Amount, usd(value), pct(value, nav)))
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ", ")
}

func pct(part, whole float64) float64 {
	if whole <= 0 {
		return 0
	}
	return part / whole * 100
}

func usd(v float64) string {
	whole, cents, _ := strings.Cut(strconv.FormatFloat(v, 'f', 2, 64), ".")
	for i := len(whole) - 3; i > 0 && whole[i-1] != '-'; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return "$" + whole + "." + cents
}
