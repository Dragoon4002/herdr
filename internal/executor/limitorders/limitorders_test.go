package limitorders

import (
	"context"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

func limits(t *testing.T) policy.Limits {
	l, err := policy.Parse(policy.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func placeLimit(t *testing.T, pool *pgxpool.Pool, price string) ledger.Order {
	var o ledger.Order
	err := pgx.BeginFunc(context.Background(), pool, func(tx pgx.Tx) error {
		var err error
		o, err = ledger.CreateOrder(context.Background(), tx, trade.Action{Type: trade.LimitPlace, Venue: trade.VenueSaucerSwap,
			AssetIn: "USDC", AssetOut: "HBAR", Amount: "10000000", Decimals: 6, Price: price, Source: "committee"}, trade.Paper, ledger.StatusOpen)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func countEvents(pool *pgxpool.Pool, typ string) int {
	var n int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM shared.events WHERE type=$1`, typ).Scan(&n)
	return n
}

func TestMoveChainsUntilMaxMoves(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	l := limits(t)
	current := placeLimit(t, pool, "0.2000")
	for i, px := range []string{"0.2010", "0.2020", "0.2030"} {
		res, err := Move(ctx, pool, current.ID, px, l)
		if err != nil || res.Cancelled {
			t.Fatalf("move %d: %+v %v", i, res, err)
		}
		if old, _ := ledger.GetOrder(ctx, pool, current.ID); old.Status != ledger.StatusMoved {
			t.Fatalf("old status %s", old.Status)
		}
		current = res.Order
	}
	res, err := Move(ctx, pool, current.ID, "0.2040", l)
	if err != nil || !res.Cancelled {
		t.Fatalf("4th move should cancel: %+v %v", res, err)
	}
	if got, _ := ledger.GetOrder(ctx, pool, current.ID); got.Status != ledger.StatusCancelled {
		t.Fatalf("status %s", got.Status)
	}
	if countEvents(pool, events.OrderStale) != 1 {
		t.Fatal("order.stale missing")
	}
}

func TestMoveBeyondDistanceCancels(t *testing.T) {
	pool := exectest.Pool(t)
	o := placeLimit(t, pool, "0.2000")
	res, err := Move(context.Background(), pool, o.ID, "0.2100", limits(t))
	if err != nil || !res.Cancelled {
		t.Fatalf("5%% move should cancel at 3%% max: %+v %v", res, err)
	}
}

func TestCancel(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	o := placeLimit(t, pool, "0.2")
	got, err := Cancel(ctx, pool, o.ID)
	if err != nil || got.Status != ledger.StatusCancelled {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := Cancel(ctx, pool, o.ID); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("second cancel err %v", err)
	}
	if _, err := Move(ctx, pool, o.ID, "0.2", limits(t)); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("move cancelled err %v", err)
	}
}

func TestMarkStale(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	far := placeLimit(t, pool, "0.2000")
	near := placeLimit(t, pool, "0.2490")
	price := func(string) (*big.Rat, bool) { return big.NewRat(1, 4), true }
	n, err := MarkStale(ctx, pool, time.Now().Add(time.Hour), limits(t), price)
	if err != nil || n != 1 {
		t.Fatalf("stale %d %v", n, err)
	}
	if got, _ := ledger.GetOrder(ctx, pool, far.ID); got.Status != ledger.StatusStale {
		t.Fatalf("far status %s", got.Status)
	}
	if got, _ := ledger.GetOrder(ctx, pool, near.ID); got.Status != ledger.StatusOpen {
		t.Fatalf("near status %s", got.Status)
	}
	if n, _ := MarkStale(ctx, pool, time.Now().Add(time.Hour), limits(t), price); n != 0 {
		t.Fatal("stale reported twice")
	}
}
