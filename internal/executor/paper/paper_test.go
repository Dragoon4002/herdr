package paper

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/redisx"
)

func TestSimulateOutAppliesFee(t *testing.T) {
	amount, _ := trade.Units("10000000", 6)
	pxIn, _ := trade.ParsePrice("1")
	pxOut, _ := trade.ParsePrice("0.25")
	got := SimulateOut(amount, pxIn, pxOut, 8, 30)
	if got.Units().String() != "3988000000" {
		t.Fatalf("got %s", got.Units())
	}
}

func place(t *testing.T, pool *pgxpool.Pool, a trade.Action) ledger.Order {
	t.Helper()
	var order ledger.Order
	err := pgx.BeginFunc(context.Background(), pool, func(tx pgx.Tx) error {
		var err error
		order, err = ledger.CreateOrder(context.Background(), tx, a, trade.Paper, ledger.StatusOpen)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return order
}

func TestMarketFill(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	_ = ledger.SeedPaper(ctx, pool, trade.USD("100"))
	order := place(t, pool, trade.Action{Type: trade.Swap, Venue: trade.VenueSaucerSwap, AssetIn: "USDC", AssetOut: "HBAR",
		Amount: "10000000", Decimals: 6, Source: "user"})
	qty, _ := trade.Units("3988000000", 8)
	if err := FillMarket(ctx, pool, order, qty, "0.25", nil); err != nil {
		t.Fatal(err)
	}
	h, _ := ledger.Holdings(ctx, pool, trade.Paper)
	if h["HBAR"].String() != "39.88" {
		t.Fatalf("holdings %v", h)
	}
}

func TestMarketFillOverdraftFailsOrder(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	_ = ledger.SeedPaper(ctx, pool, trade.USD("1"))
	order := place(t, pool, trade.Action{Type: trade.Swap, Venue: trade.VenueSaucerSwap, AssetIn: "USDC", AssetOut: "HBAR",
		Amount: "10000000", Decimals: 6, Source: "user"})
	qty, _ := trade.Units("1", 8)
	if err := FillMarket(ctx, pool, order, qty, "0.25", nil); err != nil {
		t.Fatal(err)
	}
	got, _ := ledger.GetOrder(ctx, pool, order.ID)
	if got.Status != ledger.StatusFailed {
		t.Fatalf("status %s", got.Status)
	}
}

func TestLimitFillsWhenTickCrosses(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	_ = ledger.SeedPaper(ctx, pool, trade.USD("100"))
	buy := place(t, pool, trade.Action{Type: trade.LimitPlace, Venue: trade.VenueSaucerSwap, AssetIn: "USDC", AssetOut: "HBAR",
		Amount: "10000000", Decimals: 6, Price: "0.20", Source: "user"})
	m := Matcher{DB: pool, Tokens: tokens.SaucerSwap()}

	if n, err := m.OnTick(ctx, redisx.Tick{Asset: "HBAR", Px: "0.21"}); err != nil || n != 0 {
		t.Fatalf("filled above limit: %d %v", n, err)
	}
	if n, err := m.OnTick(ctx, redisx.Tick{Asset: "HBAR", Px: "0.199"}); err != nil || n != 1 {
		t.Fatalf("did not fill: %d %v", n, err)
	}
	got, _ := ledger.GetOrder(ctx, pool, buy.ID)
	h, _ := ledger.Holdings(ctx, pool, trade.Paper)
	if got.Status != ledger.StatusFilled || h["HBAR"].String() != "49.85" {
		t.Fatalf("status %s holdings %v", got.Status, h)
	}

	sell := place(t, pool, trade.Action{Type: trade.LimitPlace, Venue: trade.VenueSaucerSwap, AssetIn: "HBAR", AssetOut: "USDC",
		Amount: "4985000000", Decimals: 8, Price: "0.30", Source: "user"})
	if n, _ := m.OnTick(ctx, redisx.Tick{Asset: "HBAR", Px: "0.31"}); n != 1 {
		t.Fatal("sell limit not filled")
	}
	if got, _ := ledger.GetOrder(ctx, pool, sell.ID); got.Status != ledger.StatusFilled {
		t.Fatalf("sell status %s", got.Status)
	}
	var filled int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM shared.events WHERE type = $1`, events.OrderFilled).Scan(&filled)
	if filled != 2 {
		t.Fatalf("order.filled events %d", filled)
	}
}
