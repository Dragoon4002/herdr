package backtest

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/eval"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

const (
	KindSpec   = "spec"
	KindPython = "python"

	// SaucerSwap's most common pool fee tier.
	DEFAULT_FEE_BPS        = 30
	DEFAULT_EQUITY         = 10_000
	MIN_SIGNIFICANT_TRADES = 30

	WarnCommittee      = "require_committee: the committee is not backtested; judge it in paper"
	WarnForecastFilter = "forecast filter not applied in backtest"
	WarnFirstAssetOnly = "only the first asset was backtested"
	WarnFewTrades      = "fewer than 30 trades; results are not statistically meaningful"
)

var (
	ErrNoCandles   = errors.New("backtest: no candles in range")
	ErrTooManyBars = fmt.Errorf("backtest: more than %d bars", spec.MAX_BARS)
)

type Strategy struct {
	Kind   string    `json:"kind"`
	Spec   spec.Spec `json:"spec"`
	Source string    `json:"source,omitempty"`
}

type HistoryFetcher interface {
	History(ctx context.Context, asset, timeframe string, from, to time.Time) ([]eval.Candle, error)
}

type PythonRunner interface {
	Signals(ctx context.Context, source string, candles []eval.Candle) ([]eval.Signal, error)
}

// Signals is the single entry point backtest, paper and live use to turn closed bars into signals.
func (st Strategy) Signals(ctx context.Context, py PythonRunner, candles []eval.Candle) ([]eval.Signal, error) {
	if st.Kind != KindPython {
		return eval.Signals(st.Spec, candles), nil
	}
	signals, err := py.Signals(ctx, st.Source, candles)
	if err == nil && len(signals) != len(candles) {
		err = fmt.Errorf("backtest: python returned %d signals for %d bars", len(signals), len(candles))
	}
	return signals, err
}

// Latest is what the live runner calls on each bar close; python receives only the trailing window.
func (st Strategy) Latest(ctx context.Context, py PythonRunner, closed []eval.Candle) (eval.Signal, error) {
	if len(closed) == 0 {
		return eval.Signal{Action: eval.Hold}, nil
	}
	if st.Kind != KindPython {
		return eval.Latest(st.Spec, closed), nil
	}
	signals, err := st.Signals(ctx, py, closed[max(0, len(closed)-spec.WINDOW_BARS):])
	if err != nil {
		return eval.Signal{}, err
	}
	return signals[len(signals)-1], nil
}

type Engine struct {
	History       HistoryFetcher
	Python        PythonRunner
	InitialEquity float64
	FeeBps        float64
}

func (e Engine) Run(ctx context.Context, st Strategy, from, to time.Time) (Report, error) {
	candles, err := e.History.History(ctx, st.Spec.Assets[0], st.Spec.Timeframe, from, to)
	if err != nil {
		return Report{}, fmt.Errorf("backtest: history: %w", err)
	}
	if len(candles) == 0 {
		return Report{}, ErrNoCandles
	}
	if len(candles) > spec.MAX_BARS {
		return Report{}, ErrTooManyBars
	}
	signals, err := st.Signals(ctx, e.Python, candles)
	if err != nil {
		return Report{}, err
	}
	cfg := Config{InitialEquity: e.InitialEquity, FeeBps: e.FeeBps, Sizing: st.Spec.Sizing}
	rep := BuildReport(candles, signals, cfg, BARS_PER_YEAR[st.Spec.Timeframe])
	rep.Warnings = warnings(st.Spec, rep.Trades)
	return rep, nil
}

func warnings(s spec.Spec, trades int) []string {
	out := []string{}
	if s.RequireCommittee {
		out = append(out, WarnCommittee)
	}
	if s.Filters.ForecastPUpGte != nil {
		out = append(out, WarnForecastFilter)
	}
	if len(s.Assets) > 1 {
		out = append(out, WarnFirstAssetOnly)
	}
	if trades < MIN_SIGNIFICANT_TRADES {
		out = append(out, WarnFewTrades)
	}
	return out
}
