package approvals

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

var now = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func create(t *testing.T, pool *pgxpool.Pool, ttl time.Duration) Approval {
	t.Helper()
	decision := int64(42)
	a := trade.Action{Type: trade.Swap, Venue: trade.VenueSaucerSwap, AssetIn: "USDC", AssetOut: "HBAR",
		Amount: "30000000", Decimals: 6, Source: "committee", DecisionID: &decision}
	var got Approval
	err := pgx.BeginFunc(context.Background(), pool, func(tx pgx.Tx) error {
		var err error
		got, err = Create(context.Background(), tx, a, trade.Paper, now.Add(ttl), policy.SourceLineage(a.Source))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func count(t *testing.T, pool *pgxpool.Pool, typ string) int {
	var n int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM shared.events WHERE type=$1`, typ).Scan(&n)
	return n
}

func TestCreateListsPendingAndPublishes(t *testing.T) {
	pool := exectest.Pool(t)
	a := create(t, pool, 15*time.Minute)
	if a.DecisionID == nil || *a.DecisionID != 42 || a.Action.AssetOut != "HBAR" {
		t.Fatalf("approval %+v", a)
	}
	list, _ := List(context.Background(), pool, StatusPending)
	if len(list) != 1 || count(t, pool, events.ApprovalPending) != 1 {
		t.Fatalf("list %v", list)
	}
}

func TestDecide(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	approved := create(t, pool, time.Minute)
	got, err := Decide(ctx, pool, approved.ID, true, now)
	if err != nil || got.Status != StatusApproved {
		t.Fatalf("approve %+v %v", got, err)
	}
	if _, err := Decide(ctx, pool, approved.ID, false, now); !errors.Is(err, ErrNotPending) {
		t.Fatalf("second decision err %v", err)
	}
	rejected := create(t, pool, time.Minute)
	if got, _ := Decide(ctx, pool, rejected.ID, false, now); got.Status != StatusRejected {
		t.Fatalf("reject status %s", got.Status)
	}
	if count(t, pool, events.ApprovalTimeout) != 1 {
		t.Fatal("reject must publish approval.timeout")
	}
}

func TestExpiry(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	late := create(t, pool, time.Minute)
	create(t, pool, time.Hour)
	if _, err := Decide(ctx, pool, late.ID, true, now.Add(2*time.Minute)); !errors.Is(err, ErrExpired) {
		t.Fatalf("approve after expiry err %v", err)
	}
	n, err := ExpireDue(ctx, pool, now.Add(2*time.Minute))
	if err != nil || n != 0 {
		t.Fatalf("already-expired re-expired: %d %v", n, err)
	}
	n, _ = ExpireDue(ctx, pool, now.Add(2*time.Hour))
	if n != 1 || count(t, pool, events.ApprovalTimeout) != 2 {
		t.Fatalf("expired %d", n)
	}
}
