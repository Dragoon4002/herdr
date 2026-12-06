package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/strategy/backtest"
	"github.com/snehendu098/herdr/internal/strategy/eval"
	"github.com/snehendu098/herdr/internal/strategy/spec"
	"github.com/snehendu098/herdr/internal/strategy/strategies"
	"github.com/snehendu098/herdr/internal/strategy/upstream"
)

var hour10 = time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

// Returns every candle that has opened by `to`, including the still-forming one, like a live feed.
type fakeHistory struct {
	mu       sync.Mutex
	candles  []eval.Candle
	failures int
}

func (f *fakeHistory) History(_ context.Context, _, _ string, _, to time.Time) ([]eval.Candle, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failures > 0 {
		f.failures--
		return nil, errors.New("market data down")
	}
	var out []eval.Candle
	for _, c := range f.candles {
		if !c.TS.After(to) {
			out = append(out, c)
		}
	}
	return out, nil
}

type fakeExecutor struct {
	mu       sync.Mutex
	proposed []upstream.Action
	pf       upstream.Portfolio
	result   string
	failures int
}

func (f *fakeExecutor) Propose(_ context.Context, a upstream.Action) (upstream.ProposeResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.proposed = append(f.proposed, a)
	if f.failures > 0 {
		f.failures--
		return upstream.ProposeResult{}, errors.New("executor down")
	}
	return upstream.ProposeResult{Result: f.result}, nil
}

func (f *fakeExecutor) Portfolio(context.Context, string) (upstream.Portfolio, error) {
	return f.pf, nil
}

type fakeKinds map[string]string

func (f fakeKinds) Kinds(context.Context) (map[string]string, error) { return f, nil }

type fixture struct {
	pool    *pgxpool.Pool
	history *fakeHistory
	exec    *fakeExecutor
	rec     strategies.Record
	runner  *Runner
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool, err := db.Connect(ctx, dbtest.StartPostgres(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func bar(ts time.Time, c float64) eval.Candle {
	return eval.Candle{TS: ts, Open: c, High: c, Low: c, Close: c}
}

func hourly(closes ...float64) []eval.Candle {
	out := make([]eval.Candle, len(closes))
	for i, c := range closes {
		out[i] = bar(hour10.Add(time.Duration(i)*time.Hour), c)
	}
	return out
}

func setup(t *testing.T, rawSpec string, candles []eval.Candle) *fixture {
	t.Helper()
	pool := testPool(t)
	var s spec.Spec
	if err := json.Unmarshal([]byte(rawSpec), &s); err != nil {
		t.Fatal(err)
	}
	rec, err := strategies.Store{DB: pool}.Create(context.Background(), "t", backtest.Strategy{Kind: backtest.KindSpec, Spec: s})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{pool: pool, rec: rec, history: &fakeHistory{candles: candles},
		exec: &fakeExecutor{result: "executed", pf: upstream.Portfolio{Equity: 1000, Positions: []upstream.Position{{Asset: "HBAR", Qty: "700", Decimals: 8}}}}}
	f.runner = f.newRunner(t)
	return f
}

func (f *fixture) newRunner(t *testing.T) *Runner {
	t.Helper()
	r := New(Deps{DB: f.pool, History: f.history, Executor: f.exec, Tokens: fakeKinds{"HBAR": "native", "NVDA": "stock"}})
	if err := r.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	return r
}

func (f *fixture) feed(t *testing.T, asset string, at ...time.Time) error {
	t.Helper()
	var errs []error
	for _, ts := range at {
		errs = append(errs, f.runner.HandleTick(context.Background(), redisx.Tick{Asset: asset, Venue: "saucerswap", Px: "1", TS: ts}))
	}
	return errors.Join(errs...)
}

func (f *fixture) signals(t *testing.T) []map[string]any {
	t.Helper()
	var got []map[string]any
	_ = events.Drain(context.Background(), f.pool, fmt.Sprint("test", time.Now().UnixNano()), []string{events.StrategySignal}, func(_ context.Context, e events.Event) error {
		var p map[string]any
		_ = json.Unmarshal(e.Payload, &p)
		got = append(got, p)
		return nil
	})
	return got
}

func hours(n int) []time.Time {
	out := make([]time.Time, n)
	for i := range out {
		out[i] = hour10.Add(time.Duration(i) * time.Hour)
	}
	return out
}

const directBuy = `{"assets":["HBAR"],"venue":"saucerswap","timeframe":"1h","indicators":{},
 "entry":{"all":[{"gt":["close",1]}]},"exit":{"stop":2,"target":4},"sizing":{"type":"fixed","value":25},"require_committee":false}`

func TestBarCloseEmitsSignalAndProposes(t *testing.T) {
	f := setup(t, directBuy, hourly(2, 2))
	if err := f.feed(t, "HBAR", hour10.Add(30*time.Minute), hour10.Add(65*time.Minute), hour10.Add(90*time.Minute)); err != nil {
		t.Fatal(err)
	}
	got := f.signals(t)
	if len(got) != 1 || got[0]["signal"] != "buy" || got[0]["asset"] != "HBAR" || got[0]["px"] != "2" {
		t.Fatalf("events %+v", got)
	}
	a := f.exec.proposed[0]
	if len(f.exec.proposed) != 1 || a.Source != fmt.Sprintf("rule:strategy:%d", f.rec.ID) || a.Type != "swap" || a.Venue != "saucerswap" ||
		a.AssetIn != "USDC" || a.AssetOut != "HBAR" || a.Amount != "25000000" || a.Decimals != 6 || a.Stop != "1.96" || a.Target != "2.08" || a.Mode != "paper" || a.CauseEventID == 0 {
		t.Fatalf("action %+v", f.exec.proposed)
	}
}

func TestRepeatedSignalIsSuppressed(t *testing.T) {
	f := setup(t, directBuy, hourly(2, 2, 2, 2))
	_ = f.feed(t, "HBAR", hours(4)...)
	if got := f.signals(t); len(got) != 1 || len(f.exec.proposed) != 1 {
		t.Fatalf("events %d proposed %d", len(got), len(f.exec.proposed))
	}
}

func TestHoldRearmsSignal(t *testing.T) {
	f := setup(t, directBuy, hourly(2, 0.5, 2))
	_ = f.feed(t, "HBAR", hours(4)...)
	if got := f.signals(t); len(got) != 2 || len(f.exec.proposed) != 2 {
		t.Fatalf("buy-hold-buy: events %d proposed %d", len(got), len(f.exec.proposed))
	}
}

func TestFailedProposeIsRetriedNextBar(t *testing.T) {
	f := setup(t, directBuy, hourly(2, 2))
	f.exec.failures = 1
	_ = f.feed(t, "HBAR", hours(3)...)
	if len(f.exec.proposed) != 2 {
		t.Fatalf("proposed %d", len(f.exec.proposed))
	}
}

func TestFailedHistoryRetriesSameBar(t *testing.T) {
	f := setup(t, directBuy, hourly(2))
	f.history.failures = 1
	if err := f.feed(t, "HBAR", hour10, hour10.Add(time.Hour)); err == nil {
		t.Fatal("want history error")
	}
	if err := f.feed(t, "HBAR", hour10.Add(61*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := f.signals(t); len(got) != 1 {
		t.Fatalf("bar dropped: %+v", got)
	}
}

func TestRestartDoesNotDoublePropose(t *testing.T) {
	f := setup(t, directBuy, hourly(2, 2, 2))
	_ = f.feed(t, "HBAR", hours(2)...)
	f.runner = f.newRunner(t)
	_ = f.feed(t, "HBAR", hour10.Add(2*time.Hour), hour10.Add(3*time.Hour))
	if got := f.signals(t); len(got) != 1 || len(f.exec.proposed) != 1 {
		t.Fatalf("events %d proposed %d", len(got), len(f.exec.proposed))
	}
}

func TestDeniedAndPendingAreHandled(t *testing.T) {
	for _, result := range []string{"denied", "pending_approval"} {
		f := setup(t, directBuy, hourly(2, 2))
		f.exec.result = result
		if err := f.feed(t, "HBAR", hours(3)...); err != nil || len(f.exec.proposed) != 1 {
			t.Fatalf("%s: err %v proposed %d", result, err, len(f.exec.proposed))
		}
	}
}

func TestCommitteeStrategyOnlyEmitsEvent(t *testing.T) {
	committee := `{"assets":["HBAR"],"venue":"saucerswap","timeframe":"1h","indicators":{},
	 "entry":{"all":[{"gt":["close",0]}]},"exit":{"stop":2},"sizing":{"type":"risk_pct","value":1},"require_committee":true}`
	f := setup(t, committee, hourly(2))
	_ = f.feed(t, "HBAR", hours(2)...)
	if got := f.signals(t); len(got) != 1 || got[0]["require_committee"] != true || len(f.exec.proposed) != 0 {
		t.Fatalf("events %+v proposed %+v", got, f.exec.proposed)
	}
}

func TestOpenBarIsNeverEvaluated(t *testing.T) {
	raw := `{"assets":["HBAR"],"venue":"saucerswap","timeframe":"1h","indicators":{},
	 "entry":{"all":[{"gt":["close",5]}]},"exit":{"stop":2},"sizing":{"type":"fixed","value":1}}`
	// The 11:00 bar is still open at 11:05; its close of 10 must not leak into evaluation.
	f := setup(t, raw, hourly(1, 10))
	_ = f.feed(t, "HBAR", hour10.Add(30*time.Minute), hour10.Add(65*time.Minute))
	if got := f.signals(t); len(got) != 0 {
		t.Fatalf("look-ahead: %+v", got)
	}
}

const alwaysSell = `{"assets":["HBAR","NVDA"],"venue":"saucerswap","timeframe":"1h","indicators":{},
 "entry":{"all":[{"lt":["close",0]}]},"exit":{"any":[{"gt":["close",0]}]},"sizing":{"type":"fixed","value":1},"require_committee":false}`

func TestSellUsesHeldQuantity(t *testing.T) {
	f := setup(t, alwaysSell, hourly(2))
	_ = f.feed(t, "HBAR", hours(2)...)
	if len(f.exec.proposed) != 1 || f.exec.proposed[0].AssetIn != "HBAR" || f.exec.proposed[0].Amount != "700" || f.exec.proposed[0].Decimals != 8 {
		t.Fatalf("proposed %+v", f.exec.proposed)
	}
}

func TestSellWithoutPositionIsSkipped(t *testing.T) {
	f := setup(t, alwaysSell, hourly(2, 2))
	if err := f.feed(t, "NVDA", hours(3)...); err != nil || len(f.exec.proposed) != 0 {
		t.Fatalf("err %v proposed %+v", err, f.exec.proposed)
	}
}

func TestStockBuyIsStockSwapOnSodax(t *testing.T) {
	raw := `{"assets":["NVDA"],"venue":"saucerswap","timeframe":"1h","indicators":{},
	 "entry":{"all":[{"gt":["close",1]}]},"exit":{"stop":2},"sizing":{"type":"fixed","value":5},"require_committee":false}`
	f := setup(t, raw, hourly(2))
	_ = f.feed(t, "NVDA", hours(2)...)
	if len(f.exec.proposed) != 1 || f.exec.proposed[0].Type != "stock_swap" || f.exec.proposed[0].Venue != "sodax" {
		t.Fatalf("proposed %+v", f.exec.proposed)
	}
}
