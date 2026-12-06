package marketdata

import (
	"context"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/redisx/redistest"
)

func TestStaleWatchEmitsOncePerTransition(t *testing.T) {
	pool, rdb := setupDB(t), redistest.Start(t)
	ctx := context.Background()
	watch := &StaleWatch{DB: pool, Redis: rdb, Assets: []string{"HBAR", "BTC"}, Venues: []string{VenueBinance}}
	tick := func() {
		_ = redisx.PublishTick(ctx, rdb, redisx.Tick{Asset: "HBAR", Venue: VenueBinance, Px: "0.05", TS: time.Now()})
	}
	expire := func() { rdb.Del(ctx, redisx.PriceKey(VenueBinance, "HBAR")) }
	staleEvents := func() int {
		var n int
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM shared.events WHERE type = $1`, events.DataStale).Scan(&n)
		return n
	}
	steps := []struct {
		before func()
		want   int
	}{
		{tick, 0},
		{expire, 1},
		{func() {}, 1},
		{tick, 1},
		{expire, 2},
	}
	for i, step := range steps {
		step.before()
		if err := watch.Run(ctx); err != nil {
			t.Fatal(err)
		}
		if got := staleEvents(); got != step.want {
			t.Fatalf("step %d: %d stale events want %d", i, got, step.want)
		}
	}
}
