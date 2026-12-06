package backtest

import (
	"encoding/json"
	"math"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/eval"
)

const (
	IN_SAMPLE_FRACTION   = 0.7
	MIN_WALKFORWARD_BARS = 2
)

// Hedera markets trade 24/7.
var BARS_PER_YEAR = map[string]float64{
	"1m": 525_600, "5m": 105_120, "15m": 35_040, "1h": 8_760, "4h": 2_190, "1d": 365,
}

type Metrics struct {
	Trades         int     `json:"trades"`
	WinRate        float64 `json:"win_rate"`
	PnLPct         float64 `json:"pnl_pct"`
	MaxDrawdownPct float64 `json:"max_drawdown_pct"`
	Sharpe         float64 `json:"sharpe"`
}

type WalkForward struct {
	SplitTS     time.Time `json:"split_ts"`
	InSample    Metrics   `json:"in_sample"`
	OutOfSample Metrics   `json:"out_of_sample"`
}

type Report struct {
	Metrics
	Equity      []EquityPoint `json:"equity"`
	Warnings    []string      `json:"warnings"`
	WalkForward *WalkForward  `json:"walk_forward,omitempty"`
	TradeList   []Trade       `json:"-"`
}

func (p EquityPoint) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]any{p.TS.UTC().Format(time.RFC3339), p.Value})
}

func BuildReport(candles []eval.Candle, signals []eval.Signal, cfg Config, barsPerYear float64) Report {
	res := Simulate(candles, signals, cfg)
	return Report{
		Metrics:     computeMetrics(res, cfg.InitialEquity, barsPerYear),
		Equity:      res.Equity,
		Warnings:    []string{},
		WalkForward: walkForward(candles, signals, cfg, barsPerYear),
		TradeList:   res.Trades,
	}
}

// Signals come from the full history so out-of-sample indicators are already warmed up.
func walkForward(candles []eval.Candle, signals []eval.Signal, cfg Config, barsPerYear float64) *WalkForward {
	split := int(float64(len(candles)) * IN_SAMPLE_FRACTION)
	if split < MIN_WALKFORWARD_BARS || len(candles)-split < MIN_WALKFORWARD_BARS {
		return nil
	}
	in := Simulate(candles[:split], signals[:split], cfg)
	out := Simulate(candles[split:], signals[split:], cfg)
	return &WalkForward{
		SplitTS:     candles[split].TS,
		InSample:    computeMetrics(in, cfg.InitialEquity, barsPerYear),
		OutOfSample: computeMetrics(out, cfg.InitialEquity, barsPerYear),
	}
}

func computeMetrics(res Result, initial, barsPerYear float64) Metrics {
	if len(res.Trades) == 0 {
		return Metrics{}
	}
	pnl, wins := 0.0, 0
	for _, tr := range res.Trades {
		pnl += tr.PnL
		if tr.PnL > 0 {
			wins++
		}
	}
	return Metrics{
		Trades:         len(res.Trades),
		WinRate:        float64(wins) / float64(len(res.Trades)),
		PnLPct:         pnl / initial * PERCENT,
		MaxDrawdownPct: maxDrawdownPct(res.Equity),
		Sharpe:         sharpe(res.Equity, barsPerYear),
	}
}

func maxDrawdownPct(equity []EquityPoint) float64 {
	peak, worst := 0.0, 0.0
	for _, p := range equity {
		peak = max(peak, p.Value)
		if peak > 0 {
			worst = max(worst, (peak-p.Value)/peak*PERCENT)
		}
	}
	return worst
}

func sharpe(equity []EquityPoint, barsPerYear float64) float64 {
	if len(equity) < 2 {
		return 0
	}
	returns := make([]float64, 0, len(equity)-1)
	for i := 1; i < len(equity); i++ {
		returns = append(returns, equity[i].Value/equity[i-1].Value-1)
	}
	mean, std := meanStd(returns)
	if std == 0 {
		return 0
	}
	return mean / std * math.Sqrt(barsPerYear)
}

func meanStd(x []float64) (mean, std float64) {
	for _, v := range x {
		mean += v
	}
	mean /= float64(len(x))
	for _, v := range x {
		std += (v - mean) * (v - mean)
	}
	return mean, math.Sqrt(std / float64(len(x)))
}
