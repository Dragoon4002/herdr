package ledger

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
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

func buyHBAR() trade.Action {
	return trade.Action{Type: trade.Swap, Venue: trade.VenueSaucerSwap, AssetIn: "USDC", AssetOut: "HBAR",
		Amount: "10000000", Decimals: 6, Source: "committee"}
}

func inTx(t *testing.T, pool *pgxpool.Pool, fn func(pgx.Tx) error) {
	t.Helper()
	if err := pgx.BeginFunc(context.Background(), pool, fn); err != nil {
		t.Fatal(err)
	}
}

func countEvents(t *testing.T, pool *pgxpool.Pool, typ string) int {
	t.Helper()
	var n int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM shared.events WHERE type=$1`, typ).Scan(&n)
	return n
}

func TestSeedIsIdempotent(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	for range 2 {
		if err := SeedPaper(ctx, pool, trade.USD("10000")); err != nil {
			t.Fatal(err)
		}
	}
	h, _ := Holdings(ctx, pool, trade.Paper)
	if h["USDC"].String() != "10000" {
		t.Fatalf("holdings %v", h)
	}
}

func TestFillMovesPositionsAndPublishes(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	_ = SeedPaper(ctx, pool, trade.USD("10000"))
	var order Order
	inTx(t, pool, func(tx pgx.Tx) error {
		var err error
		order, err = CreateOrder(ctx, tx, buyHBAR(), trade.Paper, StatusSubmitted)
		return err
	})
	qty, _ := trade.Units("4000000000", 8)
	inTx(t, pool, func(tx pgx.Tx) error {
		return ApplyFill(ctx, tx, order, Fill{QtyOut: qty, Price: "0.25"}, policy.Lineage{})
	})
	h, _ := Holdings(ctx, pool, trade.Paper)
	if h["USDC"].String() != "9990" || h["HBAR"].String() != "40" {
		t.Fatalf("holdings %v", h)
	}
	got, _ := GetOrder(ctx, pool, order.ID)
	if got.Status != StatusFilled {
		t.Fatalf("status %s", got.Status)
	}
	if countEvents(t, pool, events.OrderFilled) != 1 || countEvents(t, pool, events.PositionChanged) != 1 {
		t.Fatal("events missing")
	}
	inTx(t, pool, func(tx pgx.Tx) error {
		return ApplyFill(ctx, tx, order, Fill{QtyOut: qty, Price: "0.25"}, policy.Lineage{})
	})
	if h2, _ := Holdings(ctx, pool, trade.Paper); h2["HBAR"].String() != "40" {
		t.Fatal("double fill applied")
	}
}

func TestPaperOverdraftRejected(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	_ = SeedPaper(ctx, pool, trade.USD("5"))
	var order Order
	inTx(t, pool, func(tx pgx.Tx) error {
		var err error
		order, err = CreateOrder(ctx, tx, buyHBAR(), trade.Paper, StatusSubmitted)
		return err
	})
	qty, _ := trade.Units("4000000000", 8)
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return ApplyFill(ctx, tx, order, Fill{QtyOut: qty, Price: "0.25"}, policy.Lineage{})
	})
	if !errors.Is(err, ErrInsufficient) {
		t.Fatalf("err %v", err)
	}
}

func TestAverageCostAndEquity(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	_ = SeedPaper(ctx, pool, trade.USD("100"))
	for _, fill := range []struct{ qty, px string }{{"4000000000", "0.25"}, {"2000000000", "0.50"}} {
		var order Order
		inTx(t, pool, func(tx pgx.Tx) error {
			var err error
			order, err = CreateOrder(ctx, tx, buyHBAR(), trade.Paper, StatusSubmitted)
			return err
		})
		qty, _ := trade.Units(fill.qty, 8)
		inTx(t, pool, func(tx pgx.Tx) error {
			return ApplyFill(ctx, tx, order, Fill{QtyOut: qty, Price: fill.px}, policy.Lineage{})
		})
	}
	positions, _ := Positions(ctx, pool, trade.Paper)
	var hbar Position
	for _, p := range positions {
		if p.Asset == "HBAR" {
			hbar = p
		}
	}
	avg, _ := new(big.Rat).SetString(hbar.AvgCost)
	if avg.Cmp(big.NewRat(1, 3)) != 0 && avg.FloatString(6) != "0.333333" {
		t.Fatalf("avg cost %s", hbar.AvgCost)
	}
	px := func(asset string) (*big.Rat, bool) {
		if asset == "HBAR" {
			return big.NewRat(1, 2), true
		}
		return nil, false
	}
	equity := Equity(positions, px)
	if equity.String() != "110" {
		t.Fatalf("equity %s", equity)
	}
}

func TestSpentTodayCountsActiveBuys(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	inTx(t, pool, func(tx pgx.Tx) error {
		for _, status := range []string{StatusFilled, StatusSubmitted, StatusDenied, StatusFailed} {
			if _, err := CreateOrder(ctx, tx, buyHBAR(), trade.Paper, status); err != nil {
				return err
			}
		}
		_, err := CreateOrder(ctx, tx, buyHBAR(), trade.Live, StatusFilled)
		return err
	})
	spent, err := SpentToday(ctx, pool, trade.Paper, time.Now(), func(string) (*big.Rat, bool) { return nil, false })
	if err != nil || spent.String() != "20" {
		t.Fatalf("spent %s %v", spent, err)
	}
}

func TestRecentDenials(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	inTx(t, pool, func(tx pgx.Tx) error {
		_, err := CreateOrder(ctx, tx, buyHBAR(), trade.Paper, StatusDenied)
		return err
	})
	got, err := RecentDenials(ctx, pool, time.Now().Add(-time.Hour))
	if err != nil || len(got) != 1 || got[0].Asset != "HBAR" || got[0].Side != trade.Buy {
		t.Fatalf("denials %+v %v", got, err)
	}
}

func TestMovedOrderNeverFills(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	_ = SeedPaper(ctx, pool, trade.USD("10000"))
	var order Order
	inTx(t, pool, func(tx pgx.Tx) error {
		var err error
		order, err = CreateOrder(ctx, tx, buyHBAR(), trade.Paper, StatusMoved)
		return err
	})
	fill := Fill{QtyOut: trade.USD("40"), Price: "0.25"}
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return ApplyFill(ctx, tx, order, fill, policy.Lineage{})
	})
	if !errors.Is(err, ErrNotFillable) {
		t.Fatalf("err %v", err)
	}
	if h, _ := Holdings(ctx, pool, trade.Paper); h["USDC"].String() != "10000" {
		t.Fatalf("moved order filled: %v", h)
	}
}
