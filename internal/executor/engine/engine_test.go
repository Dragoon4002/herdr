package engine

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/hedera"
	"github.com/snehendu098/herdr/internal/money"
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
		Amount: amount, Decimals: 6, Stop: "0.2375", Source: "committee", PUp: "0.8"}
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
	if err != nil || res.Result != ResultExecuted || res.OrderID == nil || res.Mode != trade.Paper {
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

func depths(t *testing.T, pool *pgxpool.Pool, typ string) []int {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT depth FROM shared.events WHERE type=$1 ORDER BY id`, typ)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestEventDepthFollowsSource(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	if _, err := e.Propose(ctx, buy("1000000")); err != nil {
		t.Fatal(err)
	}
	human := buy("1000000")
	human.Source = "user"
	if _, err := e.Propose(ctx, human); err != nil {
		t.Fatal(err)
	}
	if got := depths(t, pool, events.OrderFilled); !slices.Equal(got, []int{1, 0}) {
		t.Fatalf("order.filled depths %v", got)
	}
}

func TestCauseEventChainsDepth(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	var parent int64
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var err error
		parent, err = events.Publish(ctx, tx, events.Draft{Source: "strategy", Type: events.MonitorFired})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = policy.RecordEquity(ctx, pool, trade.Paper, trade.USD("20000"))
	a := buy("1000000")
	a.CauseEventID = &parent
	if res, err := e.Propose(ctx, a); err != nil || res.Risk.FailedCheck != riskgate.DrawdownKill {
		t.Fatalf("propose %+v %v", res, err)
	}
	var depth int
	var cause *int64
	_ = pool.QueryRow(ctx, `SELECT depth, cause_id FROM shared.events WHERE type=$1`, events.RiskBreach).Scan(&depth, &cause)
	if depth != 1 || cause == nil || *cause != parent {
		t.Fatalf("risk.breach depth %d cause %v", depth, cause)
	}
	missing := int64(999999)
	a.CauseEventID = &missing
	if _, err := e.Propose(ctx, a); !errors.Is(err, trade.ErrInvalidAction) {
		t.Fatalf("unknown cause err %v", err)
	}
}

func TestApprovalEventsAreAIDepth(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	if _, err := policy.Propose(ctx, pool, map[string]string{policy.ApprovalAboveUSD: "0.5"}, "agent:x"); err != nil {
		t.Fatal(err)
	}
	res, err := e.Propose(ctx, buy("1000000"))
	if err != nil || res.ApprovalID == nil {
		t.Fatalf("propose %+v %v", res, err)
	}
	if _, _, err := e.DecideApproval(ctx, *res.ApprovalID, false); err != nil {
		t.Fatal(err)
	}
	if got := append(depths(t, pool, events.ApprovalPending), depths(t, pool, events.ApprovalTimeout)...); !slices.Equal(got, []int{1, 1}) {
		t.Fatalf("approval depths %v", got)
	}
}

type pausingPrices struct {
	fixedPrices
	pool *pgxpool.Pool
}

func (p pausingPrices) Price(ctx context.Context, asset string, venues []string) riskgate.Price {
	_ = policy.SetPaused(ctx, p.pool, true, "user")
	return p.fixedPrices.Price(ctx, asset, venues)
}

func TestPauseDuringDecideBlocksExecution(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	e.Prices = pausingPrices{fixedPrices{"HBAR": "0.25"}, pool}
	res, err := e.Propose(ctx, buy("10000000"))
	if err != nil || res.Result != ResultDenied || res.Risk.FailedCheck != riskgate.Paused {
		t.Fatalf("propose %+v %v", res, err)
	}
	var fills int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM exec.fills`).Scan(&fills)
	if fills != 0 {
		t.Fatalf("executed while paused: %d fills", fills)
	}
}

func TestDuplicateDecisionRejected(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	id := int64(42)
	a := buy("1000000")
	a.DecisionID = &id
	if res, err := e.Propose(ctx, a); err != nil || res.Result != ResultExecuted {
		t.Fatalf("first %+v %v", res, err)
	}
	if _, err := e.Propose(ctx, a); !errors.Is(err, ErrDuplicateDecision) {
		t.Fatalf("duplicate err %v", err)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM exec.orders WHERE decision_id = 42`).Scan(&n)
	if n != 1 {
		t.Fatalf("orders %d", n)
	}
}

type fakeQuoter struct{ out money.Amount }

func (q fakeQuoter) QuoteOut(context.Context, trade.Action) (*money.Amount, error) {
	return &q.out, nil
}

type fakeLive struct{ err, ready error }

func (l fakeLive) Ready(context.Context) error { return l.ready }
func (fakeLive) Balances(context.Context) (map[string]money.Amount, error) {
	return map[string]money.Amount{"USDC": trade.USD("1000"), "HBAR": money.FromUnits(big.NewInt(0), 8)}, nil
}
func (l fakeLive) Execute(context.Context, ledger.Order, int64, string) error { return l.err }

func liveEngine(t *testing.T, execErr error) (*Engine, *pgxpool.Pool) {
	e, pool := newEngine(t)
	if err := policy.GoLive(context.Background(), pool, "user", policy.GO_LIVE_PHRASE); err != nil {
		t.Fatal(err)
	}
	e.Live = fakeLive{err: execErr}
	e.Cfg.OracleVenues = []string{"pyth"}
	e.Quotes = fakeQuoter{out: money.FromUnits(big.NewInt(400_000_000), 8)}
	return e, pool
}

func TestUncertainLiveOrderIsUnknownAndCounts(t *testing.T) {
	e, pool := liveEngine(t, &hedera.UncertainError{TxHash: "0xabc", Err: context.DeadlineExceeded})
	ctx := context.Background()
	res, err := e.Propose(ctx, buy("1000000"))
	if !errors.Is(err, hedera.ErrUncertain) || res.OrderID == nil {
		t.Fatalf("propose %+v %v", res, err)
	}
	got, _ := ledger.GetOrder(ctx, pool, *res.OrderID)
	if got.Status != ledger.StatusUnknown || got.VenueRef == nil || *got.VenueRef != "0xabc" {
		t.Fatalf("order %+v", got)
	}
	spent, _ := ledger.SpentToday(ctx, pool, trade.Live, time.Now(), func(string) (*big.Rat, bool) { return big.NewRat(1, 4), true })
	if spent.String() != "1" {
		t.Fatalf("unknown order not counted: %s", spent)
	}
	again, _ := e.Propose(ctx, buy("1000000"))
	if again.Risk.FailedCheck != riskgate.Cooldown {
		t.Fatalf("re-proposal %+v", again)
	}
}

func needApproval(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := policy.Propose(context.Background(), pool, map[string]string{policy.ApprovalAboveUSD: "0.5"}, "agent:x"); err != nil {
		t.Fatal(err)
	}
}

func TestApprovalBindsMode(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	needApproval(t, pool)
	res, err := e.Propose(ctx, buy("1000000"))
	if err != nil || res.ApprovalID == nil {
		t.Fatalf("propose %+v %v", res, err)
	}
	if err := policy.GoLive(ctx, pool, "user", policy.GO_LIVE_PHRASE); err != nil {
		t.Fatal(err)
	}
	e.Live, e.Quotes, e.Cfg.OracleVenues = fakeLive{}, fakeQuoter{out: money.FromUnits(big.NewInt(400_000_000), 8)}, []string{"pyth"}
	_, exec, err := e.DecideApproval(ctx, *res.ApprovalID, true)
	if err != nil || exec == nil || exec.Risk.FailedCheck != riskgate.ModeMismatch {
		t.Fatalf("paper approval ran live: %+v %v", exec, err)
	}
}

func TestApprovalReopensWhenExecutionErrors(t *testing.T) {
	e, pool := liveEngine(t, nil)
	ctx := context.Background()
	needApproval(t, pool)
	res, err := e.Propose(ctx, buy("1000000"))
	if err != nil || res.ApprovalID == nil {
		t.Fatalf("propose %+v %v", res, err)
	}
	e.Live = fakeLive{ready: ErrLiveUnavailable}
	if _, _, err := e.DecideApproval(ctx, *res.ApprovalID, true); !errors.Is(err, ErrLiveUnavailable) {
		t.Fatalf("err %v", err)
	}
	var status string
	_ = pool.QueryRow(ctx, `SELECT status FROM exec.approvals WHERE id = $1`, *res.ApprovalID).Scan(&status)
	if status != "pending" {
		t.Fatalf("approval left %s after failed execution", status)
	}
}

func seedStocks(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO market.sodax_tokens (symbol, name, kind, token_id, evm_address, decimals) VALUES
			('NVDA', 'Nvidia', 'stock', '0.0.10839711', '0x0000000000000000000000000000000000a5659f', 8),
			('TSLA', 'Tesla', 'stock', '0.0.10839712', '0x0000000000000000000000000000000000a565a0', 8),
			('USDC', 'USD Coin', 'stable', '0.0.456858', '0x000000000000000000000000000000000006f89a', 6);
		INSERT INTO market.sodax_pairs (base, quote, status) VALUES ('NVDA', 'TSLA', 'ok'), ('NVDA', 'USDC', 'ok')`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestStockKindsDecideType(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	seedStocks(t, pool)
	e.Prices = fixedPrices{"HBAR": "0.25", "NVDA": "180", "TSLA": "250"}
	e.StockMarketOpen = func(context.Context) (bool, error) { return true, nil }
	stockToStock := trade.Action{Type: trade.Swap, Venue: trade.VenueSodax, AssetIn: "TSLA", AssetOut: "NVDA",
		Amount: "100000000", Decimals: 8, Stop: "170", Source: "committee", PUp: "0.8"}
	if res, _ := e.Propose(ctx, stockToStock); res.Risk.FailedCheck != riskgate.PairUnsupported {
		t.Fatalf("stock↔stock %+v", res.Risk)
	}
	disguised := trade.Action{Type: trade.Swap, Venue: trade.VenueSodax, AssetIn: "USDC", AssetOut: "NVDA",
		Amount: "1000000", Decimals: 6, Stop: "170", Source: "committee", PUp: "0.8"}
	res, err := e.Propose(ctx, disguised)
	if err != nil || res.OrderID == nil {
		t.Fatalf("stock buy %+v %v", res, err)
	}
	if got, _ := ledger.GetOrder(ctx, pool, *res.OrderID); got.Type != trade.StockSwap {
		t.Fatalf("type %s", got.Type)
	}
}

func TestStockMarketHoursFailClosed(t *testing.T) {
	e, pool := newEngine(t)
	ctx := context.Background()
	seedStocks(t, pool)
	e.Prices = fixedPrices{"HBAR": "0.25", "NVDA": "180"}
	buy := trade.Action{Type: trade.StockSwap, Venue: trade.VenueSodax, AssetIn: "USDC", AssetOut: "NVDA",
		Amount: "1000000", Decimals: 6, Stop: "170", Source: "user"}
	clocks := []func(context.Context) (bool, error){
		nil,
		func(context.Context) (bool, error) { return false, errors.New("marketdata down") },
		func(context.Context) (bool, error) { return false, nil },
	}
	start := e.Now()
	for i, clock := range clocks {
		e.StockMarketOpen = clock
		e.Now = func() time.Time { return start.Add(time.Duration(i) * time.Hour) }
		if res, err := e.Propose(ctx, buy); err != nil || res.Risk.FailedCheck != riskgate.MarketClosed {
			t.Fatalf("clock %d: %+v %v", i, res.Risk, err)
		}
	}
	e.Now = func() time.Time { return start.Add(time.Duration(len(clocks)) * time.Hour) }
	e.StockMarketOpen = func(context.Context) (bool, error) { return true, nil }
	if res, err := e.Propose(ctx, buy); err != nil || res.Result != ResultExecuted {
		t.Fatalf("open: %+v %v", res, err)
	}
}

func TestNonHederaTokenDenied(t *testing.T) {
	ctx := context.Background()
	for _, venue := range []string{trade.VenueSodax, trade.VenueSaucerSwap} {
		e, pool := newEngine(t)
		seedStocks(t, pool)
		e.Prices = fixedPrices{"HBAR": "0.25", "SOL": "150"}
		a := trade.Action{Type: trade.Swap, Venue: venue, AssetIn: "USDC", AssetOut: "SOL",
			Amount: "1000000", Decimals: 6, Stop: "140", Source: "committee", PUp: "0.8"}
		if res, _ := e.Propose(ctx, a); res.Result != ResultDenied || res.Mode != trade.Paper || res.Risk.FailedCheck != riskgate.PairUnsupported {
			t.Fatalf("%s USDC→SOL %+v", venue, res)
		}
	}
}

func TestLiveSodaxNeedsKey(t *testing.T) {
	e, pool := liveEngine(t, nil)
	ctx := context.Background()
	seedStocks(t, pool)
	e.Prices = fixedPrices{"HBAR": "0.25", "NVDA": "180", "USDC": "1"}
	e.SODAXKey = func(context.Context) (string, error) { return "", nil }
	buy := trade.Action{Type: trade.StockSwap, Venue: trade.VenueSodax, AssetIn: "USDC", AssetOut: "NVDA",
		Amount: "1000000", Decimals: 6, Stop: "170", Source: "committee", PUp: "0.8"}
	if res, err := e.Propose(ctx, buy); err != nil || res.Risk.FailedCheck != riskgate.SODAXKeyMissing {
		t.Fatalf("res %+v err %v", res.Risk, err)
	}
}
