package marketdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/redisx/redistest"
)

// Recorded HBAR/USD latestRoundData: answer 0x4a2886 = 0.04860038.
const hbarRoundData = "0x000000000000000000000000000000000000000000000001000000000000a2b400000000000000000000000000000000000000000000000000000000004a2886000000000000000000000000000000000000000000000000000000006b14ee4b000000000000000000000000000000000000000000000000000000006b14ee57000000000000000000000000000000000000000000000001000000000000a2b4"

func fakeChainlink(t *testing.T) Chainlink {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"` + hbarRoundData + `"}`))
	}))
	t.Cleanup(srv.Close)
	return Chainlink{RPC: staticSetting(srv.URL), HTTP: srv.Client()}
}

func TestChainlinkPrice(t *testing.T) {
	px, updated, err := fakeChainlink(t).Price(context.Background(), "HBAR")
	if err != nil || px != 0.04860038 || updated.Unix() != 0x6b14ee57 {
		t.Fatalf("px %v updated %v err %v", px, updated, err)
	}
}

func TestDivergencePublishesOncePerCooldown(t *testing.T) {
	pool, rdb := setupDB(t), redistest.Start(t)
	ctx := context.Background()
	check := &DivergenceCheck{Chainlink: fakeChainlink(t), DB: pool, Redis: rdb, ThresholdPct: 2, Assets: []string{"HBAR", "BTC"}}
	setPx := func(px string) {
		_ = redisx.PublishTick(ctx, rdb, redisx.Tick{Asset: "HBAR", Venue: VenueBinance, Px: px, TS: time.Now()})
	}
	countEvents := func() int {
		var n int
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM shared.events WHERE type = $1`, events.DataDivergence).Scan(&n)
		return n
	}
	setPx("0.0487")
	if err := check.Run(ctx); err != nil || countEvents() != 0 {
		t.Fatalf("aligned price alerted: %v %d", err, countEvents())
	}
	setPx("0.06")
	_ = check.Run(ctx)
	_ = check.Run(ctx)
	if countEvents() != 1 {
		t.Fatalf("events %d want 1", countEvents())
	}
}

func TestDivergenceRetriesAfterFailedPublish(t *testing.T) {
	pool, rdb := setupDB(t), redistest.Start(t)
	ctx := context.Background()
	unreachable, err := pgxpool.New(ctx, "postgres://nobody@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unreachable.Close)
	check := &DivergenceCheck{Chainlink: fakeChainlink(t), DB: unreachable, Redis: rdb, ThresholdPct: 2, Assets: []string{"HBAR"}}
	_ = redisx.PublishTick(ctx, rdb, redisx.Tick{Asset: "HBAR", Venue: VenueBinance, Px: "0.06", TS: time.Now()})
	if err := check.Run(ctx); err == nil {
		t.Fatal("want publish error")
	}
	check.DB = pool
	if err := check.Run(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM shared.events WHERE type = $1`, events.DataDivergence).Scan(&n)
	if n != 1 {
		t.Fatalf("events %d want 1 after recovery", n)
	}
}
