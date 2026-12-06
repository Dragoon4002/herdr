package riskgate

import (
	"fmt"
	"math/big"
	"time"

	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/money"
)

type Code string

const (
	Paused              Code = "paused"
	ModeMismatch        Code = "mode_mismatch"
	DrawdownKill        Code = "drawdown_kill"
	Cooldown            Code = "cooldown"
	PairUnsupported     Code = "pair_unsupported"
	SODAXKeyMissing     Code = "sodax_key_missing"
	MarketClosed        Code = "market_closed"
	StalePrice          Code = "stale_price"
	QuoteUnavailable    Code = "quote_unavailable"
	InsufficientBalance Code = "insufficient_balance"
	PerTradeCap         Code = "per_trade_cap"
	DailyCap            Code = "daily_cap"
	RiskPerTrade        Code = "risk_per_trade"
	MaxPosition         Code = "max_position"
	Slippage            Code = "slippage"
	OracleUnavailable   Code = "oracle_unavailable"
	OracleDeviation     Code = "oracle_deviation"
	ForecastFilter      Code = "forecast_filter"
)

const BPS = policy.MAX_BPS

type Price struct {
	Px    *big.Rat
	Stale bool
}

type Portfolio struct {
	Equity     money.Amount
	Peak       money.Amount
	SpentToday money.Amount
	Holdings   map[string]money.Amount
}

type Decision struct {
	Asset string
	Side  string
	At    time.Time
}

type Input struct {
	Action          trade.Action
	Limits          policy.Limits
	Mode            trade.Mode
	Paused          bool
	PairSupported   bool
	SODAXKeyMissing bool
	StockMarketOpen bool
	Prices          map[string]Price
	Oracle          map[string]*big.Rat
	QuoteOut        *money.Amount
	Portfolio       Portfolio
	Recent          []Decision
	Now             time.Time
	Approved        bool
}

type Check struct {
	Name   Code   `json:"name"`
	Passed bool   `json:"passed"`
	Reason string `json:"reason,omitempty"`
}

type Result struct {
	Passed        bool         `json:"passed"`
	FailedCheck   Code         `json:"failed_check,omitempty"`
	Reason        string       `json:"reason,omitempty"`
	Checks        []Check      `json:"checks"`
	NeedsApproval bool         `json:"-"`
	NotionalUSD   money.Amount `json:"-"`
}

type eval struct {
	Input
	notional money.Amount
	asset    string
}

type rule struct {
	code Code
	fn   func(*eval) string
}

// Order is the contract: the first failing rule is the one reported.
var checks = []rule{
	{Paused, checkPaused},
	{ModeMismatch, checkMode},
	{DrawdownKill, checkDrawdown},
	{Cooldown, checkCooldown},
	{PairUnsupported, checkPair},
	{SODAXKeyMissing, checkSODAXKey},
	{MarketClosed, checkMarketHours},
	{StalePrice, checkFreshness},
	{QuoteUnavailable, checkQuote},
	{InsufficientBalance, checkBalance},
	{PerTradeCap, checkPerTrade},
	{DailyCap, checkDaily},
	{RiskPerTrade, checkRisk},
	{MaxPosition, checkPosition},
	{Slippage, checkSlippage},
	{OracleUnavailable, checkOracleAvailable},
	{OracleDeviation, checkOracle},
	{ForecastFilter, checkForecast},
}

func Evaluate(in Input) Result {
	e := &eval{Input: in, asset: in.Action.TradedAsset()}
	e.notional = e.notionalUSD()
	result := Result{Passed: true, NotionalUSD: e.notional}
	for _, r := range checks {
		reason := r.fn(e)
		result.Checks = append(result.Checks, Check{Name: r.code, Passed: reason == "", Reason: reason})
		if reason != "" {
			result.Passed, result.FailedCheck, result.Reason = false, r.code, reason
			return result
		}
	}
	result.NeedsApproval = !in.Approved && e.notional.Cmp(in.Limits.ApprovalAboveUSD) > 0
	return result
}

func (e *eval) isBuy() bool { return e.Action.Side() == trade.Buy }

func (e *eval) price(asset string) (*big.Rat, bool) {
	if trade.IsStable(asset) {
		return big.NewRat(1, 1), true
	}
	p, ok := e.Prices[asset]
	if !ok || p.Px == nil || p.Stale {
		return nil, false
	}
	return p.Px, true
}

func (e *eval) notionalUSD() money.Amount {
	px, ok := e.price(e.Action.AssetIn)
	if !ok {
		return trade.USD("0")
	}
	return trade.NotionalUSD(e.Action.AmountIn(), px)
}

// Limit orders execute at their own price, so risk is measured from there.
func (e *eval) entryPrice() *big.Rat {
	if e.Action.IsLimit() {
		p, _ := trade.ParsePrice(e.Action.Price)
		return p
	}
	p, _ := e.price(e.Action.AssetOut)
	return p
}

func fail(format string, args ...any) string { return fmt.Sprintf(format, args...) }

func bpsOf(part, whole *big.Rat) *big.Rat {
	if whole.Sign() == 0 {
		return big.NewRat(BPS, 1)
	}
	return new(big.Rat).Mul(new(big.Rat).Quo(part, whole), big.NewRat(BPS, 1))
}
