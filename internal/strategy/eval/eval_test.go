package eval

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/spec"
)

func mustSpec(t *testing.T, raw string) spec.Spec {
	t.Helper()
	var s spec.Spec
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func candlesFromCloses(closes ...float64) []Candle {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]Candle, len(closes))
	for i, c := range closes {
		out[i] = Candle{TS: start.Add(time.Duration(i) * time.Hour), Open: c, High: c + 1, Low: c - 1, Close: c, Volume: 10}
	}
	return out
}

const crossSpec = `{
  "indicators": {"sma": {"type": "sma", "params": {"period": 3}}},
  "entry": {"all": [{"cross_above": ["close", "sma"]}]},
  "exit": {"any": [{"cross_below": ["close", "sma"]}], "stop": 2, "target": 4}
}`

var zigzag = []float64{10, 10, 10, 13, 14, 15, 9, 8, 7, 12, 13}

func actions(signals []Signal) []string {
	out := make([]string, len(signals))
	for i, s := range signals {
		out[i] = s.Action
	}
	return out
}

func TestSignalsCrossover(t *testing.T) {
	got := actions(Signals(mustSpec(t, crossSpec), candlesFromCloses(zigzag...)))
	want := []string{Hold, Hold, Hold, Buy, Hold, Hold, Sell, Hold, Hold, Buy, Hold}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestBuyCarriesStopAndTarget(t *testing.T) {
	signals := Signals(mustSpec(t, crossSpec), candlesFromCloses(zigzag...))
	if *signals[3].Stop != 2 || *signals[3].Target != 4 {
		t.Fatalf("signal %+v", signals[3])
	}
}

// Look-ahead guard: a bar's signal must not change when later bars are removed.
func TestSignalsNeverSeeFutureBars(t *testing.T) {
	s := mustSpec(t, `{
	  "indicators": {"rsi": {"type": "rsi", "params": {"period": 3}}, "m": {"type": "macd", "params": {"fast": 2, "slow": 4, "signal": 2}},
	    "bb": {"type": "bollinger", "params": {"period": 3, "k": 1}}, "atr": {"type": "atr", "params": {"period": 2}}},
	  "entry": {"any": [{"lt": ["rsi", 40]}, {"cross_above": ["m", "m.signal"]}, {"lt": ["close", "bb.lower"]}]},
	  "exit": {"any": [{"gt": ["rsi", 60]}, {"gt": ["atr", 3]}]}
	}`)
	candles := candlesFromCloses(zigzag...)
	full := actions(Signals(s, candles))
	for k := 1; k <= len(candles); k++ {
		if prefix := actions(Signals(s, candles[:k])); !slices.Equal(prefix, full[:k]) {
			t.Fatalf("bar %d: truncated %v vs full %v", k, prefix, full[:k])
		}
	}
}

// Live evaluates the last WINDOW_BARS closed bars, so history older than the window must not change a signal.
func TestSignalsUseRollingWindow(t *testing.T) {
	s := mustSpec(t, `{"indicators": {"ema": {"type": "ema", "params": {"period": 100}}},
	  "entry": {"all": [{"gt": ["close", "ema"]}]}, "exit": {"any": [{"lt": ["close", "ema"]}]}}`)
	n := spec.WINDOW_BARS + 50
	a, b := make([]float64, n), make([]float64, n)
	for i := range a {
		a[i] = 100 + float64(i%9)
		b[i] = a[i]
		if i < 50 {
			b[i] = 1000
		}
	}
	got, want := Signals(s, candlesFromCloses(a...)), Signals(s, candlesFromCloses(b...))
	if got[n-1] != want[n-1] {
		t.Fatalf("pre-window history leaked: %+v vs %+v", got[n-1], want[n-1])
	}
	for i := range got {
		if latest := Latest(s, candlesFromCloses(a[:i+1]...)); !reflect.DeepEqual(latest, got[i]) {
			t.Fatalf("bar %d: Latest %+v vs Signals %+v", i, latest, got[i])
		}
	}
}

func TestAllRequiresEveryCondition(t *testing.T) {
	s := mustSpec(t, `{"indicators": {}, "entry": {"all": [{"gt": ["close", 11]}, {"lt": ["close", 14]}]}, "exit": {"stop": 1}}`)
	got := actions(Signals(s, candlesFromCloses(10, 12, 15)))
	if !slices.Equal(got, []string{Hold, Buy, Hold}) {
		t.Fatalf("got %v", got)
	}
}

func TestLatestEvaluatesLastClosedBar(t *testing.T) {
	s := mustSpec(t, crossSpec)
	if got := Latest(s, candlesFromCloses(zigzag[:7]...)); got.Action != Sell {
		t.Fatalf("got %+v", got)
	}
	if got := Latest(s, nil); got.Action != Hold {
		t.Fatalf("empty history: %+v", got)
	}
}
