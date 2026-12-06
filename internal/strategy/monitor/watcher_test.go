package monitor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/redisx/redistest"
)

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

func firedEvents(t *testing.T, pool *pgxpool.Pool) []events.Event {
	t.Helper()
	var got []events.Event
	err := events.Drain(context.Background(), pool, "test", []string{events.MonitorFired}, func(_ context.Context, e events.Event) error {
		got = append(got, e)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func createMonitor(t *testing.T, store Store) Monitor {
	t.Helper()
	m, err := store.Create(context.Background(), Monitor{
		Condition: Condition{Asset: "HBAR", Op: OpLt, Price: 0.1, BandPct: 2},
		Action:    json.RawMessage(`{"type":"notify"}`),
		Cooldown:  15 * time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func tick(px string) redisx.Tick {
	return redisx.Tick{Asset: "HBAR", Venue: "saucerswap", Px: px, TS: time.Now()}
}

func TestWatcherFiresOnceAndPersists(t *testing.T) {
	pool := testPool(t)
	store := Store{DB: pool}
	m := createMonitor(t, store)
	w := NewWatcher(pool)
	ctx := context.Background()
	if err := w.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	for _, px := range []string{"0.0999", "0.1005", "0.0998", "0.101", "0.0990"} {
		if err := w.HandleTick(ctx, tick(px)); err != nil {
			t.Fatal(err)
		}
	}
	got := firedEvents(t, pool)
	if len(got) != 1 || got[0].Depth != 0 {
		t.Fatalf("events %+v", got)
	}
	var payload struct {
		MonitorID int64  `json:"monitor_id"`
		Px        string `json:"px"`
		Source    string `json:"source"`
	}
	err := json.Unmarshal(got[0].Payload, &payload)
	if err != nil || payload.MonitorID != m.ID || payload.Px != "0.0999" || payload.Source != fmt.Sprintf("rule:monitor:%d", m.ID) {
		t.Fatalf("payload %s", got[0].Payload)
	}
	stored, err := store.Get(ctx, m.ID)
	if err != nil || stored.Status != StatusFired || stored.LastFired == nil || stored.Cooldown != 15*time.Minute {
		t.Fatalf("stored %+v err %v", stored, err)
	}
}

func TestWatcherIgnoresStaleTicksAndOtherAssets(t *testing.T) {
	pool := testPool(t)
	createMonitor(t, Store{DB: pool})
	w := NewWatcher(pool)
	ctx := context.Background()
	_ = w.Reload(ctx)
	old := tick("0.05")
	old.TS = time.Now().Add(-time.Hour)
	other := tick("0.05")
	other.Asset = "USDC"
	for _, tk := range []redisx.Tick{old, other} {
		if err := w.HandleTick(ctx, tk); err != nil {
			t.Fatal(err)
		}
	}
	if got := firedEvents(t, pool); len(got) != 0 {
		t.Fatalf("events %+v", got)
	}
}

func TestFailingMonitorDoesNotStarveOthers(t *testing.T) {
	pool := testPool(t)
	store := Store{DB: pool}
	gone, kept := createMonitor(t, store), createMonitor(t, store)
	w := NewWatcher(pool)
	ctx := context.Background()
	_ = w.Reload(ctx)
	// Deleted after the snapshot: its write fails, the next monitor must still fire.
	_ = store.Delete(ctx, gone.ID)
	if err := w.HandleTick(ctx, tick("0.05")); err == nil {
		t.Fatal("want error for the deleted monitor")
	}
	got := firedEvents(t, pool)
	var payload struct {
		MonitorID int64 `json:"monitor_id"`
	}
	if len(got) == 1 {
		_ = json.Unmarshal(got[0].Payload, &payload)
	}
	if len(got) != 1 || payload.MonitorID != kept.ID {
		t.Fatalf("events %+v", got)
	}
}

func TestStoreDelete(t *testing.T) {
	store := Store{DB: testPool(t)}
	m := createMonitor(t, store)
	ctx := context.Background()
	if err := store.Delete(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err %v", err)
	}
	if err := store.Delete(ctx, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete err %v", err)
	}
}

func TestWatcherRunConsumesRedisTicks(t *testing.T) {
	pool := testPool(t)
	rdb := redistest.Start(t)
	createMonitor(t, Store{DB: pool})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	go func() { _ = NewWatcher(pool).Run(ctx, rdb) }()
	for ctx.Err() == nil {
		_ = redisx.PublishTick(ctx, rdb, tick("0.05"))
		if len(firedEvents(t, pool)) == 1 {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("monitor never fired from redis tick")
}
