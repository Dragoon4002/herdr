package runner

import (
	"context"
	"encoding/json"
	"strconv"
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

type fakeHistory struct{ candles []eval.Candle }

func (f fakeHistory) History(context.Context, string, string, time.Time, time.Time) ([]eval.Candle, error) {
	return f.candles, nil
}

type fakeExecutor struct {
	mu       sync.Mutex
	proposed []upstream.Action
	pf       upstream.Portfolio
}

func (f *fakeExecutor) Propose(_ context.Context, a upstream.Action) (upstream.ProposeResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.proposed = append(f.proposed, a)
	return upstream.ProposeResult{Result: "executed"}, nil
}

func (f *fakeExecutor) Portfolio(context.Context, string) (upstream.Portfolio, error) {
	return f.pf, nil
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

func setup(t *testing.T, rawSpec string, candles []eval.Candle) (*Runner, *fakeExecutor, strategies.Record) {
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
	exec := &fakeExecutor{pf: upstream.Portfolio{Equity: 1000, Positions: []upstream.Position{{Asset: "HBAR", Qty: "700", Decimals: 8}}}}
	r := New(pool, fakeHistory{candles: candles}, nil, exec)
	if err := r.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	return r, exec, rec
}

func feed(t *testing.T, r *Runner, at ...time.Time) {
	t.Helper()
	for _, ts := range at {
		if err := r.HandleTick(context.Background(), redisx.Tick{Asset: "HBAR", Venue: "saucerswap", Px: "1", TS: ts}); err != nil {
			t.Fatal(err)
		}
	}
}

func signalEvents(t *testing.T, r *Runner) []map[string]any {
	t.Helper()
	var got []map[string]any
	_ = events.Drain(context.Background(), r.db, "test", []string{events.StrategySignal}, func(_ context.Context, e events.Event) error {
		var p map[string]any
		_ = json.Unmarshal(e.Payload, &p)
		got = append(got, p)
		return nil
	})
	return got
}

const directBuy = `{"assets":["HBAR"],"venue":"saucerswap","timeframe":"1h","indicators":{},
 "entry":{"all":[{"gt":["close",0]}]},"exit":{"stop":2,"target":4},"sizing":{"type":"fixed","value":25},"require_committee":false}`

func TestBarCloseEmitsSignalAndProposes(t *testing.T) {
	r, exec, rec := setup(t, directBuy, []eval.Candle{bar(hour10.Add(-time.Hour), 1), bar(hour10, 2)})
	feed(t, r, hour10.Add(30*time.Minute), hour10.Add(65*time.Minute), hour10.Add(90*time.Minute))
	got := signalEvents(t, r)
	if len(got) != 1 || got[0]["signal"] != "buy" || got[0]["asset"] != "HBAR" || got[0]["px"] != "2" {
		t.Fatalf("events %+v", got)
	}
	if len(exec.proposed) != 1 {
		t.Fatalf("proposed %+v", exec.proposed)
	}
	a := exec.proposed[0]
	if a.Source != "rule:"+itoa(rec.ID) || a.AssetIn != "USDC" || a.AssetOut != "HBAR" || a.Amount != "25000000" || a.Decimals != 6 || a.Stop != "1.96" || a.Target != "2.08" || a.Mode != "paper" {
		t.Fatalf("action %+v", a)
	}
}

func TestRepeatedSignalIsSuppressed(t *testing.T) {
	r, exec, _ := setup(t, directBuy, []eval.Candle{bar(hour10, 2)})
	feed(t, r, hour10, hour10.Add(time.Hour), hour10.Add(2*time.Hour), hour10.Add(3*time.Hour))
	if got := signalEvents(t, r); len(got) != 1 || len(exec.proposed) != 1 {
		t.Fatalf("events %d proposed %d", len(got), len(exec.proposed))
	}
}

func TestCommitteeStrategyOnlyEmitsEvent(t *testing.T) {
	committee := `{"assets":["HBAR"],"venue":"saucerswap","timeframe":"1h","indicators":{},
	 "entry":{"all":[{"gt":["close",0]}]},"exit":{"stop":2},"sizing":{"type":"risk_pct","value":1},"require_committee":true}`
	r, exec, _ := setup(t, committee, []eval.Candle{bar(hour10, 2)})
	feed(t, r, hour10, hour10.Add(time.Hour))
	if got := signalEvents(t, r); len(got) != 1 || got[0]["require_committee"] != true || len(exec.proposed) != 0 {
		t.Fatalf("events %+v proposed %+v", got, exec.proposed)
	}
}

func TestOpenBarIsNeverEvaluated(t *testing.T) {
	spec := `{"assets":["HBAR"],"venue":"saucerswap","timeframe":"1h","indicators":{},
	 "entry":{"all":[{"gt":["close",5]}]},"exit":{"stop":2},"sizing":{"type":"fixed","value":1}}`
	// The 11:00 bar is still open at 11:05; its close of 10 must not leak into evaluation.
	r, _, _ := setup(t, spec, []eval.Candle{bar(hour10, 1), bar(hour10.Add(time.Hour), 10)})
	feed(t, r, hour10.Add(30*time.Minute), hour10.Add(65*time.Minute))
	if got := signalEvents(t, r); len(got) != 0 {
		t.Fatalf("look-ahead: %+v", got)
	}
}

func TestSellUsesHeldQuantity(t *testing.T) {
	sell := `{"assets":["HBAR"],"venue":"saucerswap","timeframe":"1h","indicators":{},
	 "entry":{"all":[{"lt":["close",0]}]},"exit":{"any":[{"gt":["close",0]}]},"sizing":{"type":"fixed","value":1},"require_committee":false}`
	r, exec, _ := setup(t, sell, []eval.Candle{bar(hour10, 2)})
	feed(t, r, hour10, hour10.Add(time.Hour))
	if len(exec.proposed) != 1 || exec.proposed[0].AssetIn != "HBAR" || exec.proposed[0].Amount != "700" || exec.proposed[0].Decimals != 8 {
		t.Fatalf("proposed %+v", exec.proposed)
	}
}

func itoa(id int64) string { return strconv.FormatInt(id, 10) }
