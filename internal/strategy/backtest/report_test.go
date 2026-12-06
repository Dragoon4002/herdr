package backtest

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/snehendu098/herdr/internal/strategy/eval"
)

func TestMetrics(t *testing.T) {
	res := Result{
		Trades: []Trade{{PnL: 50}, {PnL: -30}, {PnL: 10}, {PnL: -10}},
		Equity: []EquityPoint{{Value: 1000}, {Value: 1100}, {Value: 880}, {Value: 990}, {Value: 1020}},
	}
	m := computeMetrics(res, 1000, 1)
	if m.Trades != 4 || m.WinRate != 0.5 || !near(m.PnLPct, 2) || !near(m.MaxDrawdownPct, 20) {
		t.Fatalf("%+v", m)
	}
	if m.Sharpe == 0 || math.IsNaN(m.Sharpe) {
		t.Fatalf("sharpe %v", m.Sharpe)
	}
}

func TestMetricsWithoutTradesAreZero(t *testing.T) {
	m := computeMetrics(Result{Equity: []EquityPoint{{Value: 1000}, {Value: 1000}}}, 1000, 1)
	if m != (Metrics{}) {
		t.Fatalf("%+v", m)
	}
}

func TestReportHasWalkForwardAndJSONShape(t *testing.T) {
	ohlc := make([][4]float64, 20)
	actions := make([]string, 20)
	for i := range ohlc {
		ohlc[i] = flat(10 + float64(i%5))
		actions[i] = []string{eval.Buy, eval.Hold, eval.Hold, eval.Sell, eval.Hold}[i%5]
	}
	candles := bars(ohlc...)
	rep := BuildReport(candles, sigs(actions...), allIn, BARS_PER_YEAR["1h"])
	if rep.WalkForward == nil || rep.WalkForward.InSample.Trades == 0 || rep.WalkForward.OutOfSample.Trades == 0 {
		t.Fatalf("walk forward %+v", rep.WalkForward)
	}
	if rep.Trades != rep.WalkForward.InSample.Trades+rep.WalkForward.OutOfSample.Trades {
		t.Fatalf("trades %d vs %+v", rep.Trades, rep.WalkForward)
	}
	raw, _ := json.Marshal(rep)
	for _, key := range []string{`"trades":`, `"win_rate":`, `"pnl_pct":`, `"max_drawdown_pct":`, `"sharpe":`, `"equity":[["2026-01-01T00:00:00Z",1000]`, `"warnings":[]`, `"walk_forward":`} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("missing %s in %s", key, raw)
		}
	}
}
