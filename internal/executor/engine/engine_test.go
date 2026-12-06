package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/hedera"
)

type fixedPrices map[string]string

func (f fixedPrices) Price(_ context.Context, asset string, _ []string) riskgate.Price {
	px, ok := f[asset]
	if !ok {
		return riskgate.Price{Stale: true}
	}
	p, _ := trade.ParsePrice(px)
	return riskgate.Price{Px: p}
}

func newEngine(t *testing.T) (*Engine, *pgxpool.Pool) {
	pool := exectest.Pool(t)
	if err := ledger.SeedPaper(context.Background(), pool, trade.USD("10000")); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	return &Engine{DB: pool, Prices: fixedPrices{"HBAR": "0.25"}, Now: func() time.Time { return now }}, pool
}

func buy(amount string) trade.Action {
	return trade.Action{Type: trade.Swap, Venue: trade.VenueSaucerSwap, AssetIn: "USDC", AssetOut: "HBAR",
		Amount: amount, Decimals: 6, Stop: "0.2375", Source: "committee"}
}

func countEvents(pool *pgxpool.Pool, typ string) int {
	var n int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM shared.events WHERE type=$1`, typ).Scan(&n)
	return n
}

func TestPaperSwapExecutes(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	res, err := e.Propose(ctx, buy("10000000"))
	if err != nil || res.Result != ResultExecuted || res.OrderID == nil {
		t.Fatalf("propose %+v %v", res, err)
	}
	h, _ := ledger.Holdings(ctx, pool, trade.Paper)
	if h["HBAR"].String() != "39.88" || h["USDC"].String() != "9990" {
		t.Fatalf("holdings %v", h)
	}
	port, err := e.Portfolio(ctx, trade.Paper)
	if err != nil || len(port.Positions) != 1 || port.Cash[0].Asset != "USDC" {
		t.Fatalf("portfolio %+v %v", port, err)
	}
}

func TestDenialStartsCooldown(t *testing.T) {
	e, _ := newEngine(t)
	ctx := context.Background()
	res, _ := e.Propose(ctx, buy("25000000"))
	if res.Result != ResultDenied || res.Risk.FailedCheck != riskgate.PerTradeCap {
		t.Fatalf("first %+v", res)
	}
	res, _ = e.Propose(ctx, buy("5000000"))
	if res.Result != ResultDenied || res.Risk.FailedCheck != riskgate.Cooldown {
		t.Fatalf("re-proposal %+v", res)
	}
}

func TestApprovalFlow(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	if _, err := policy.Propose(ctx, pool, map[string]string{policy.PerTradeUSD: "50", policy.PerDayUSD: "100"}, "user"); err != nil {
		t.Fatal(err)
	}
	pending, _ := policy.Pending(ctx, pool)
	for _, p := range pending {
		if _, err := policy.Confirm(ctx, pool, p.ID, "user"); err != nil {
			t.Fatal(err)
		}
	}
	res, err := e.Propose(ctx, buy("30000000"))
	if err != nil || res.Result != ResultPendingApproval || res.ApprovalID == nil {
		t.Fatalf("propose %+v %v", res, err)
	}
	_, exec, err := e.DecideApproval(ctx, *res.ApprovalID, true)
	if err != nil || exec == nil || exec.Result != ResultExecuted {
		t.Fatalf("approve %+v %v", exec, err)
	}
}

func TestDrawdownKillPauses(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	if _, err := policy.RecordEquity(ctx, pool, trade.Paper, trade.USD("20000")); err != nil {
		t.Fatal(err)
	}
	res, _ := e.Propose(ctx, buy("1000000"))
	if res.Risk.FailedCheck != riskgate.DrawdownKill {
		t.Fatalf("result %+v", res)
	}
	if paused, _ := policy.Paused(ctx, pool); !paused || countEvents(pool, events.RiskBreach) != 1 {
		t.Fatal("kill switch not engaged")
	}
	res, _ = e.Propose(ctx, buy("1000000"))
	if res.Risk.FailedCheck != riskgate.Paused {
		t.Fatalf("after kill %+v", res)
	}
}

func TestLiveWithoutWalletFails(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	if err := policy.GoLive(ctx, pool, "user", policy.GO_LIVE_PHRASE); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Propose(ctx, buy("1000000")); !errors.Is(err, ErrLiveUnavailable) {
		t.Fatalf("err %v", err)
	}
}

func TestPairChecks(t *testing.T) {
	e, _ := newEngine(t)
	ctx := context.Background()
	stock := trade.Action{Type: trade.StockSwap, Venue: trade.VenueSodax, AssetIn: "USDC", AssetOut: "NVDA",
		Amount: "1000000", Decimals: 6, Stop: "100", Source: "user"}
	if res, _ := e.Propose(ctx, stock); res.Risk.FailedCheck != riskgate.PairUnsupported {
		t.Fatalf("sodax without pair row %+v", res)
	}
	limit := buy("1000000")
	limit.Type, limit.Price = trade.LimitPlace, "0.24"
	if res, err := e.Propose(ctx, limit); err != nil || res.Result != ResultExecuted {
		t.Fatalf("paper limit %+v %v", res, err)
	}
}

func TestLimitMoveAndCancel(t *testing.T) {
	e, _ := newEngine(t)
	ctx := context.Background()
	limit := buy("1000000")
	limit.Type, limit.Price = trade.LimitPlace, "0.24"
	placed, _ := e.Propose(ctx, limit)
	moved, err := e.Propose(ctx, trade.Action{Type: trade.LimitMove, Venue: trade.VenueSaucerSwap, OrderID: placed.OrderID, Price: "0.241", Source: "committee"})
	if err != nil || moved.Result != ResultExecuted || *moved.OrderID == *placed.OrderID {
		t.Fatalf("move %+v %v", moved, err)
	}
	cancelled, err := e.Propose(ctx, trade.Action{Type: trade.LimitCancel, Venue: trade.VenueSaucerSwap, OrderID: moved.OrderID, Source: "user"})
	if err != nil || cancelled.Result != ResultExecuted {
		t.Fatalf("cancel %+v %v", cancelled, err)
	}
}

func TestBalancesBySymbol(t *testing.T) {
	held := []hedera.TokenBalance{{TokenID: "0.0.456858", Balance: 5_000_000}, {TokenID: "0.0.999", Balance: 1}}
	got := balancesBySymbol(150_000_000, held, tokens.SaucerSwap())
	if got["HBAR"].String() != "1.5" || got["USDC"].String() != "5" || len(got) != 2 {
		t.Fatalf("balances %v", got)
	}
}
