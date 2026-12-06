package backtest

import (
	"math"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/eval"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

var start = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// bar(o,h,l,c)
func bars(ohlc ...[4]float64) []eval.Candle {
	out := make([]eval.Candle, len(ohlc))
	for i, b := range ohlc {
		out[i] = eval.Candle{TS: start.Add(time.Duration(i) * time.Hour), Open: b[0], High: b[1], Low: b[2], Close: b[3]}
	}
	return out
}

func flat(px float64) [4]float64 { return [4]float64{px, px, px, px} }

func sigs(actions ...string) []eval.Signal {
	out := make([]eval.Signal, len(actions))
	for i, a := range actions {
		out[i] = eval.Signal{Action: a}
	}
	return out
}

func pct(v float64) *float64 { return &v }

var allIn = Config{InitialEquity: 1000, Sizing: spec.Sizing{Type: spec.SizingFixed, Value: 1_000_000}}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestFillsAtNextBarOpen(t *testing.T) {
	candles := bars(flat(10), [4]float64{10, 10, 10, 11}, [4]float64{12, 13, 12, 13}, [4]float64{20, 20, 20, 20}, flat(20))
	res := Simulate(candles, sigs(eval.Hold, eval.Buy, eval.Hold, eval.Sell, eval.Hold), allIn)
	if len(res.Trades) != 1 {
		t.Fatalf("trades %+v", res.Trades)
	}
	tr := res.Trades[0]
	if tr.EntryPx != 12 || !tr.EntryTS.Equal(candles[2].TS) || tr.ExitPx != 20 || !tr.ExitTS.Equal(candles[4].TS) {
		t.Fatalf("trade %+v", tr)
	}
	if !near(tr.PnL, 1000*20.0/12-1000) {
		t.Fatalf("pnl %v", tr.PnL)
	}
}

func TestFeesChargedBothSides(t *testing.T) {
	cfg := allIn
	cfg.FeeBps = 30
	res := Simulate(bars(flat(10), flat(10), flat(10), flat(10)), sigs(eval.Buy, eval.Sell, eval.Hold, eval.Hold), cfg)
	notional := 1000 / 1.003
	wantPnL := notional*(1-0.003) - 1000
	if len(res.Trades) != 1 || !near(res.Trades[0].PnL, wantPnL) {
		t.Fatalf("trades %+v want pnl %v", res.Trades, wantPnL)
	}
}

func TestStopFillsAtStopOrGapOpen(t *testing.T) {
	buy := []eval.Signal{{Action: eval.Buy, Stop: pct(10)}, {Action: eval.Hold}, {Action: eval.Hold}}
	intrabar := Simulate(bars(flat(100), [4]float64{100, 101, 85, 95}, flat(95)), buy, allIn)
	gap := Simulate(bars(flat(100), flat(100), [4]float64{80, 81, 70, 75}), buy, allIn)
	if intrabar.Trades[0].ExitPx != 90 || intrabar.Trades[0].Reason != ExitStop {
		t.Fatalf("intrabar %+v", intrabar.Trades)
	}
	if gap.Trades[0].ExitPx != 80 {
		t.Fatalf("gap %+v", gap.Trades)
	}
}

func TestTargetAndStopSameBarAssumesStop(t *testing.T) {
	buy := []eval.Signal{{Action: eval.Buy, Stop: pct(5), Target: pct(5)}, {Action: eval.Hold}}
	res := Simulate(bars(flat(100), [4]float64{100, 110, 90, 100}), buy, allIn)
	if res.Trades[0].Reason != ExitStop {
		t.Fatalf("%+v", res.Trades)
	}
	target := Simulate(bars(flat(100), [4]float64{100, 110, 99, 100}), buy, allIn)
	if target.Trades[0].ExitPx != 105 || target.Trades[0].Reason != ExitTarget {
		t.Fatalf("%+v", target.Trades)
	}
}

func TestSignalOnLastBarIsNotFilled(t *testing.T) {
	res := Simulate(bars(flat(10), flat(10)), sigs(eval.Hold, eval.Buy), allIn)
	if len(res.Trades) != 0 {
		t.Fatalf("%+v", res.Trades)
	}
}

func TestOpenPositionClosedAtEnd(t *testing.T) {
	res := Simulate(bars(flat(10), flat(10), flat(15)), sigs(eval.Buy, eval.Hold, eval.Hold), allIn)
	if len(res.Trades) != 1 || res.Trades[0].Reason != ExitEnd || res.Trades[0].ExitPx != 15 {
		t.Fatalf("%+v", res.Trades)
	}
}

func TestRiskPctSizing(t *testing.T) {
	cfg := Config{InitialEquity: 1000, Sizing: spec.Sizing{Type: spec.SizingRiskPct, Value: 1}}
	buy := []eval.Signal{{Action: eval.Buy, Stop: pct(2)}, {Action: eval.Hold}}
	res := Simulate(bars(flat(10), flat(10)), buy, cfg)
	// 1% of 1000 at risk over a 2% stop = 500 notional.
	if !near(res.Trades[0].Qty, 50) {
		t.Fatalf("%+v", res.Trades)
	}
}

func TestEquityPrefixIsStableUnderTruncation(t *testing.T) {
	candles := bars(flat(10), flat(11), flat(9), flat(12), flat(14), flat(13))
	signals := sigs(eval.Buy, eval.Hold, eval.Sell, eval.Buy, eval.Hold, eval.Hold)
	full := Simulate(candles, signals, allIn)
	for k := 2; k < len(candles); k++ {
		part := Simulate(candles[:k], signals[:k], allIn)
		for i := range part.Equity {
			if !near(part.Equity[i].Value, full.Equity[i].Value) {
				t.Fatalf("k=%d bar %d: %v vs %v", k, i, part.Equity[i], full.Equity[i])
			}
		}
	}
}
