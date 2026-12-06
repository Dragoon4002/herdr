package strategies

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/strategy/backtest"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

func testStore(t *testing.T) Store {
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
	return Store{DB: pool}
}

func TestStoreLifecycle(t *testing.T) {
	store := testStore(t)
	ctx := context.Background()
	var s spec.Spec
	_ = json.Unmarshal([]byte(`{"assets":["HBAR"],"timeframe":"1h","entry":{"all":[{"lt":["close",1]}]},"sizing":{"type":"fixed","value":5}}`), &s)
	created, err := store.Create(ctx, "dip", backtest.Strategy{Kind: backtest.KindSpec, Spec: s})
	if err != nil || created.ID == 0 || created.Status != StatusActive || created.Mode != ModePaper {
		t.Fatalf("created %+v err %v", created, err)
	}
	py, _ := store.Create(ctx, "py", backtest.Strategy{Kind: backtest.KindPython, Source: "def on_bar(h): pass", Spec: s})
	if err := store.Stop(ctx, py.ID); err != nil {
		t.Fatal(err)
	}
	active, err := store.Active(ctx)
	if err != nil || len(active) != 1 || active[0].ID != created.ID || active[0].Spec.Entry.All[0].Right.Value != 1 {
		t.Fatalf("active %+v err %v", active, err)
	}
	all, _ := store.List(ctx)
	got, _ := store.Get(ctx, py.ID)
	if len(all) != 2 || got.Status != StatusStopped || got.Source == "" {
		t.Fatalf("all %d got %+v", len(all), got)
	}
	if _, err := store.Get(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err %v", err)
	}
	if err := store.Stop(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err %v", err)
	}
}
