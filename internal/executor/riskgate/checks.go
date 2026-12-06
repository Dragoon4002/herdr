package riskgate

import (
	"math/big"
	"strings"

	"github.com/snehendu098/herdr/internal/executor/trade"
)

func checkPaused(e *eval) string {
	if e.Paused {
		return fail("trading is paused (kill switch)")
	}
	return ""
}

func checkMode(e *eval) string {
	if e.Action.Mode != "" && e.Action.Mode != e.Mode {
		return fail("action expects %s mode but executor is in %s", e.Action.Mode, e.Mode)
	}
	return ""
}

func checkDrawdown(e *eval) string {
	peak := trade.RatOf(e.Portfolio.Peak)
	if peak.Sign() <= 0 {
		return ""
	}
	drop := new(big.Rat).Sub(peak, trade.RatOf(e.Portfolio.Equity))
	if bpsOf(drop, peak).Cmp(big.NewRat(e.Limits.DrawdownKillBps, 1)) >= 0 {
		return fail("equity %s is %s%% below peak %s", e.Portfolio.Equity, pct(bpsOf(drop, peak)), e.Portfolio.Peak)
	}
	return ""
}

// The cooldown stops the AI re-proposing a denied trade; a human placing an order has already decided.
func checkCooldown(e *eval) string {
	if e.Approved || !isAISource(e.Action.Source) {
		return ""
	}
	side := e.Action.Side()
	for _, d := range e.Recent {
		if d.Asset == e.asset && d.Side == side && e.Now.Sub(d.At) < e.Limits.Cooldown {
			return fail("%s %s was denied or expired at %s; cooldown %s", side, e.asset, d.At.Format("15:04:05Z"), e.Limits.Cooldown)
		}
	}
	return ""
}

func checkPair(e *eval) string {
	if !e.PairSupported {
		return fail("%s→%s not supported on %s", e.Action.AssetIn, e.Action.AssetOut, e.Action.Venue)
	}
	return ""
}

func checkSODAXKey(e *eval) string {
	if e.SODAXKeyMissing {
		return fail("no SODAX api key configured; add one in settings")
	}
	return ""
}

// Tokenized stocks only mint and burn while SODAX's session is open, in paper and live alike.
func checkMarketHours(e *eval) string {
	if e.Action.IsStockType() && !e.StockMarketOpen {
		return fail("US stock market closed — tokenized stocks trade Mon 02:00 – Sat 02:00 Berlin")
	}
	return ""
}

func checkFreshness(e *eval) string {
	for _, asset := range []string{e.Action.AssetIn, e.Action.AssetOut} {
		if _, ok := e.price(asset); !ok {
			return fail("no fresh price for %s", asset)
		}
	}
	return ""
}

// Live market orders need a venue quote to set minOut; without one we refuse rather than trade blind.
func checkQuote(e *eval) string {
	if e.Mode == trade.Live && !e.Action.IsLimit() && e.QuoteOut == nil {
		return fail("no %s quote for %s→%s", e.Action.Venue, e.Action.AssetIn, e.Action.AssetOut)
	}
	return ""
}

func checkBalance(e *eval) string {
	held, ok := e.Portfolio.Holdings[e.Action.AssetIn]
	if !ok || held.Decimals() != e.Action.Decimals || held.Cmp(e.Action.AmountIn()) < 0 {
		return fail("holding %s %s, need %s", held, e.Action.AssetIn, e.Action.AmountIn())
	}
	return ""
}

func checkPerTrade(e *eval) string {
	if e.notional.Cmp(e.Limits.PerTradeUSD) > 0 {
		return fail("trade $%s exceeds per-trade cap $%s", e.notional, e.Limits.PerTradeUSD)
	}
	return ""
}

func checkDaily(e *eval) string {
	total, err := e.Portfolio.SpentToday.Add(e.notional)
	if err != nil || total.Cmp(e.Limits.PerDayUSD) > 0 {
		return fail("today $%s + $%s exceeds daily cap $%s", e.Portfolio.SpentToday, e.notional, e.Limits.PerDayUSD)
	}
	return ""
}

func checkRisk(e *eval) string {
	if !e.isBuy() {
		return ""
	}
	if e.Action.Stop == "" {
		return fail("stop required for directional buy")
	}
	entry, stop := e.entryPrice(), mustPrice(e.Action.Stop)
	if stop.Cmp(entry) >= 0 {
		return fail("stop %s must be below entry %s", e.Action.Stop, entry.FloatString(6))
	}
	lossFraction := new(big.Rat).Quo(new(big.Rat).Sub(entry, stop), entry)
	risk := new(big.Rat).Mul(trade.RatOf(e.notional), lossFraction)
	budget := new(big.Rat).Mul(trade.RatOf(e.Portfolio.Equity), big.NewRat(e.Limits.RiskPerTradeBps, BPS))
	if risk.Cmp(budget) > 0 {
		return fail("risk $%s exceeds %s%% of equity ($%s)", risk.FloatString(2), pct(big.NewRat(e.Limits.RiskPerTradeBps, 1)), budget.FloatString(2))
	}
	return ""
}

func checkPosition(e *eval) string {
	if !e.isBuy() {
		return ""
	}
	px, _ := e.price(e.asset)
	post := trade.RatOf(e.notional)
	if held, ok := e.Portfolio.Holdings[e.asset]; ok {
		post.Add(post, trade.RatOf(trade.ValueUSD(held, px)))
	}
	ceiling := new(big.Rat).Mul(trade.RatOf(e.Portfolio.Equity), big.NewRat(e.Limits.MaxPositionBps, BPS))
	if post.Cmp(ceiling) > 0 {
		return fail("%s position $%s would exceed cap $%s", e.asset, post.FloatString(2), ceiling.FloatString(2))
	}
	return ""
}

func checkSlippage(e *eval) string {
	if e.QuoteOut == nil || e.Action.IsLimit() {
		return ""
	}
	pxOut, _ := e.price(e.Action.AssetOut)
	fair := trade.RatOf(trade.QtyForUSD(e.notional, e.QuoteOut.Decimals(), pxOut))
	shortfall := new(big.Rat).Sub(fair, trade.RatOf(*e.QuoteOut))
	if shortfall.Sign() > 0 && bpsOf(shortfall, fair).Cmp(big.NewRat(e.Limits.SlippageBps, 1)) > 0 {
		return fail("quote is %s%% worse than market (max %s%%)", pct(bpsOf(shortfall, fair)), pct(big.NewRat(e.Limits.SlippageBps, 1)))
	}
	return ""
}

// Live trades fail closed without an independent reference price; paper tolerates the gap.
func checkOracleAvailable(e *eval) string {
	if e.Mode != trade.Live || trade.IsStable(e.asset) {
		return ""
	}
	if ref := e.Oracle[e.asset]; ref == nil || ref.Sign() <= 0 {
		return fail("no fresh oracle price for %s", e.asset)
	}
	return ""
}

func checkOracle(e *eval) string {
	ref, ok := e.Oracle[e.asset]
	if !ok || ref == nil || ref.Sign() <= 0 {
		return ""
	}
	market := e.entryPrice()
	if !e.isBuy() {
		market, _ = e.price(e.asset)
	}
	gap := new(big.Rat).Abs(new(big.Rat).Sub(market, ref))
	if bpsOf(gap, ref).Cmp(big.NewRat(e.Limits.OracleDeviationBps, 1)) > 0 {
		return fail("%s price %s deviates %s%% from oracle %s", e.asset, market.FloatString(6), pct(bpsOf(gap, ref)), ref.FloatString(6))
	}
	return ""
}

// Humans and user-authored rules decide for themselves; the p_up gate guards AI-originated buys only.
func checkForecast(e *eval) string {
	if !e.isBuy() || e.Limits.ForecastPUpMin.Sign() == 0 || e.Action.Forecast == trade.FORECAST_OFF || !isAISource(e.Action.Source) {
		return ""
	}
	if e.Action.PUp == "" {
		return fail("buy needs p_up (or forecast off when the backend is disabled)")
	}
	p, _ := new(big.Rat).SetString(e.Action.PUp)
	if p.Cmp(e.Limits.ForecastPUpMin) < 0 {
		return fail("forecast p_up %s below minimum %s", e.Action.PUp, e.Limits.ForecastPUpMin.FloatString(2))
	}
	return ""
}

func isAISource(source string) bool {
	return source == "committee" || strings.HasPrefix(source, "agent:")
}

func mustPrice(s string) *big.Rat {
	p, err := trade.ParsePrice(s)
	if err != nil {
		return new(big.Rat)
	}
	return p
}

func pct(bps *big.Rat) string { return new(big.Rat).Quo(bps, big.NewRat(100, 1)).FloatString(2) }
