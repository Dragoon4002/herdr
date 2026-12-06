package backtest

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/eval"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

type fakeHistory struct {
	candles []eval.Candle
	err     error
	asked   []string
}

func (f *fakeHistory) History(_ context.Context, asset, tf string, _, _ time.Time) ([]eval.Candle, error) {
	f.asked = append(f.asked, asset+"/"+tf)
	return f.candles, f.err
}

type fakePython struct{ action string }

func (f fakePython) Signals(_ context.Context, _ string, candles []eval.Candle) ([]eval.Signal, error) {
	out := make([]eval.Signal, len(candles))
	for i := range out {
		out[i] = eval.Signal{Action: f.action}
	}
	return out, nil
}

func testSpec(t *testing.T, raw string) spec.Spec {
	t.Helper()
	var s spec.Spec
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func rampCandles(n int) []eval.Candle {
	ohlc := make([][4]float64, n)
	for i := range ohlc {
		ohlc[i] = flat(10 + float64(i%7))
	}
	return bars(ohlc...)
}

const engineSpec = `{"assets":["HBAR","NVDA"],"venue":"saucerswap","timeframe":"1h",
 "indicators":{"sma":{"type":"sma","params":{"period":3}}},
 "entry":{"all":[{"cross_above":["close","sma"]}]},"exit":{"any":[{"cross_below":["close","sma"]}]},
 "sizing":{"type":"fixed","value":100},"filters":{"forecast_p_up_gte":0.7},"require_committee":true}`

func TestEngineRunsSpecAndWarns(t *testing.T) {
	hist := &fakeHistory{candles: rampCandles(40)}
	eng := Engine{History: hist, InitialEquity: 1000, FeeBps: DEFAULT_FEE_BPS}
	rep, err := eng.Run(context.Background(), Strategy{Kind: KindSpec, Spec: testSpec(t, engineSpec)}, start, start.Add(40*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Trades == 0 || !slices.Equal(hist.asked, []string{"HBAR/1h"}) {
		t.Fatalf("trades %d asked %v", rep.Trades, hist.asked)
	}
	for _, w := range []string{WarnCommittee, WarnForecastFilter, WarnFirstAssetOnly} {
		if !slices.Contains(rep.Warnings, w) {
			t.Fatalf("missing warning %q in %v", w, rep.Warnings)
		}
	}
}

func TestEngineRunsPython(t *testing.T) {
	eng := Engine{History: &fakeHistory{candles: rampCandles(10)}, Python: fakePython{action: eval.Hold}, InitialEquity: 1000}
	st := Strategy{Kind: KindPython, Source: "def on_bar(h): ...", Spec: testSpec(t, `{"assets":["HBAR"],"timeframe":"1h","sizing":{"type":"fixed","value":1}}`)}
	rep, err := eng.Run(context.Background(), st, start, start)
	if err != nil || rep.Trades != 0 || len(rep.Equity) != 10 {
		t.Fatalf("rep %+v err %v", rep, err)
	}
}

func TestLiveAndBacktestParity(t *testing.T) {
	st := Strategy{Kind: KindSpec, Spec: testSpec(t, `{"indicators":{"ema":{"type":"ema","params":{"period":50}},"rsi":{"type":"rsi","params":{"period":14}}},
	 "entry":{"all":[{"cross_above":["close","ema"]},{"lt":["rsi",70]}]},"exit":{"any":[{"cross_below":["close","ema"]}]}}`)}
	candles := rampCandles(spec.WINDOW_BARS + 100)
	ctx := context.Background()
	backtested, err := st.Signals(ctx, nil, candles)
	if err != nil {
		t.Fatal(err)
	}
	for i := range candles {
		live, err := st.Latest(ctx, nil, candles[:i+1])
		if err != nil || !reflect.DeepEqual(live, backtested[i]) {
			t.Fatalf("bar %d: live %+v backtest %+v err %v", i, live, backtested[i], err)
		}
	}
}

func TestPythonLatestSendsOnlyTheWindow(t *testing.T) {
	py := &recordingPython{}
	st := Strategy{Kind: KindPython, Source: "def on_bar(h): ..."}
	if _, err := st.Latest(context.Background(), py, rampCandles(spec.WINDOW_BARS+10)); err != nil {
		t.Fatal(err)
	}
	if py.lastLen != spec.WINDOW_BARS {
		t.Fatalf("sent %d bars", py.lastLen)
	}
}

type recordingPython struct{ lastLen int }

func (r *recordingPython) Signals(ctx context.Context, src string, candles []eval.Candle) ([]eval.Signal, error) {
	r.lastLen = len(candles)
	return fakePython{action: eval.Hold}.Signals(ctx, src, candles)
}

func TestEngineFailsWithoutCandles(t *testing.T) {
	for _, hist := range []*fakeHistory{{}, {err: errors.New("down")}} {
		eng := Engine{History: hist, InitialEquity: 1000}
		if _, err := eng.Run(context.Background(), Strategy{Kind: KindSpec, Spec: testSpec(t, engineSpec)}, start, start); err == nil {
			t.Fatal("want error")
		}
	}
}
