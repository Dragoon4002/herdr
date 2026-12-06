package fundlive

import (
	"context"
	"errors"
	"math/big"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/executor/engine"
	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/fund"
	"github.com/snehendu098/herdr/internal/money"
	"github.com/snehendu098/herdr/internal/settings"
)

var (
	vaultA = common.HexToAddress("0x00000000000000000000000000000000000000a1")
	vaultB = common.HexToAddress("0x00000000000000000000000000000000000000b2")
	usdc   = common.HexToAddress("0x0000000000000000000000000000000000000c01")
	nvda   = common.HexToAddress("0x0000000000000000000000000000000000000c02")
)

type tradeCall struct {
	vault, in, out   common.Address
	amountIn, minOut *big.Int
	id               common.Hash
}

type fakeChain struct {
	mu      sync.Mutex
	funds   []common.Address
	states  map[common.Address]fund.State
	quote   *big.Int
	trades  []tradeCall
	settled []common.Address
	created []fund.CreateParams
}

func (f *fakeChain) Address() common.Address {
	return common.HexToAddress("0x5262c1cC5a74ed6BDEFC2C6908C19B1A11af9133")
}
func (f *fakeChain) Funds(context.Context) ([]common.Address, error) { return f.funds, nil }
func (f *fakeChain) State(_ context.Context, v common.Address) (fund.State, error) {
	return f.states[v], nil
}
func (f *fakeChain) Quote(context.Context, common.Address, common.Address, *big.Int) (*big.Int, error) {
	return f.quote, nil
}
func (f *fakeChain) Price(_ context.Context, token common.Address) (*big.Int, time.Time, error) {
	return big.NewInt(135_00000000), time.Now(), nil
}
func (f *fakeChain) Trade(_ context.Context, vault, in, out common.Address, amountIn, minOut *big.Int, id common.Hash) (fund.TradeResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trades = append(f.trades, tradeCall{vault, in, out, amountIn, minOut, id})
	return fund.TradeResult{TxHash: "0xfeed", AmountOut: big.NewInt(73_000_000_000_000_000)}, nil
}
func (f *fakeChain) Settle(_ context.Context, v common.Address) (fund.SettleResult, error) {
	f.settled = append(f.settled, v)
	return fund.SettleResult{TxHash: "0x5e77", NavUSD: big.NewInt(1_000_000_000_00), SharePriceUSD: big.NewInt(1_00000000),
		Deposits: big.NewInt(1), Redemptions: big.NewInt(0)}, nil
}
func (f *fakeChain) CreateFund(_ context.Context, p fund.CreateParams) (common.Address, string, error) {
	f.created = append(f.created, p)
	return vaultB, "0xc4ea7e", nil
}

type fakeSync struct {
	calls [][]string
	err   error
}

func (s *fakeSync) Sync(_ context.Context, symbols []string) error {
	s.calls = append(s.calls, symbols)
	return s.err
}

type memSetting struct{ vault string }

func (m *memSetting) FundVault(context.Context) (string, error)      { return m.vault, nil }
func (m *memSetting) SetFundVault(_ context.Context, v string) error { m.vault = v; return nil }

type stalePrices struct{}

func (stalePrices) Price(context.Context, string, []string) riskgate.Price {
	return riskgate.Price{Stale: true}
}

func deployments() fund.Deployments {
	return fund.Deployments{ChainID: 296, Tokens: []fund.Token{
		{Symbol: "hUSDC", Address: usdc.Hex(), Decimals: 6, Kind: "stable"},
		{Symbol: "hNVDA", Address: nvda.Hex(), Decimals: 18, Kind: "stock"}}}
}

func vaultState(usdcUnits string, pending fund.Pending) fund.State {
	return fund.State{Holdings: []fund.Holding{{Symbol: "hUSDC", Address: usdc.Hex(), Decimals: 6, Units: usdcUnits}}, Pending: pending}
}

func newDesk(t *testing.T, pool *pgxpool.Pool) (*Desk, *fakeChain, *fakeSync) {
	chain := &fakeChain{funds: []common.Address{vaultA}, quote: big.NewInt(74_000_000_000_000_000),
		states: map[common.Address]fund.State{vaultA: vaultState("1000000000", fund.NewPending(big.NewInt(0), big.NewInt(0), 0))}}
	syncer := &fakeSync{}
	return &Desk{Chain: chain, Tokens: deployments(), DB: pool, Setting: &memSetting{}, Identity: NoIdentity{},
		HCS: NoHCS{}, Sync: syncer, Network: settings.Testnet, Now: time.Now, Background: context.Background()}, chain, syncer
}

func TestTokenUnitsRescalesToTokenDecimals(t *testing.T) {
	order := ledger.Order{Amount: "1500000", Decimals: 6}
	if got := TokenUnits(order, fund.Token{Decimals: 18}).String(); got != "1500000000000000000" {
		t.Fatalf("up %s", got)
	}
	order = ledger.Order{Amount: "10000000", Decimals: 6}
	if got := TokenUnits(order, fund.Token{Decimals: 6}).String(); got != "10000000" {
		t.Fatalf("same %s", got)
	}
}

func TestDecisionKey(t *testing.T) {
	id := int64(42)
	if DecisionKey(ledger.Order{ID: 7, DecisionID: &id}) != "42" || DecisionKey(ledger.Order{ID: 7}) != "order-7" {
		t.Fatal("decision key")
	}
}

func TestOffchainQuoteChargesVenueFee(t *testing.T) {
	got := OffchainQuote(money.MustParse("135", 6), big.NewRat(1, 1), big.NewRat(135, 1), 18)
	if got.String() != "0.999" {
		t.Fatalf("got %s", got)
	}
}

func liveEngine(t *testing.T) (*engine.Engine, *Desk, *fakeChain, *fakeSync, *pgxpool.Pool) {
	pool := exectest.Pool(t)
	if err := policy.GoLive(context.Background(), pool, "user", policy.GO_LIVE_PHRASE); err != nil {
		t.Fatal(err)
	}
	desk, chain, syncer := newDesk(t, pool)
	prices := Prices{Next: stalePrices{}, Desk: desk}
	e := &engine.Engine{DB: pool, Prices: prices, Quotes: Quotes{Prices: prices, Desk: desk}, Live: desk, Now: time.Now,
		Cfg: engine.Config{OracleVenues: []string{"pyth"}, ForceVenue: trade.VenueHerdr, FundAssets: deployments().Symbols()}}
	return e, desk, chain, syncer, pool
}

func buyNVDA() trade.Action {
	id := int64(42)
	return trade.Action{Type: trade.StockSwap, Venue: trade.VenueSodax, AssetIn: "hUSDC", AssetOut: "hNVDA",
		Amount: "10000000", Decimals: 6, Stop: "120", Source: "committee", PUp: "0.8", DecisionID: &id}
}

func TestTestnetLiveTradesThroughVault(t *testing.T) {
	e, _, chain, syncer, pool := liveEngine(t)
	ctx := context.Background()
	res, err := e.Propose(ctx, buyNVDA())
	if err != nil || res.Result != engine.ResultExecuted {
		t.Fatalf("propose %+v %v", res, err)
	}
	if len(chain.trades) != 1 || len(syncer.calls) != 1 || syncer.calls[0][0] != "hNVDA" || len(syncer.calls[0]) != 1 {
		t.Fatalf("trades %+v syncs %v", chain.trades, syncer.calls)
	}
	call := chain.trades[0]
	minOut := new(big.Int).Div(new(big.Int).Mul(chain.quote, big.NewInt(9900)), big.NewInt(10000))
	if call.vault != vaultA || call.in != usdc || call.out != nvda || call.amountIn.String() != "10000000" ||
		call.minOut.Cmp(minOut) != 0 || call.id != fund.DecisionID("42") {
		t.Fatalf("trade args %+v", call)
	}
	var txID, txURL string
	err = pool.QueryRow(ctx, `SELECT payload->>'tx_id', payload->>'tx_url' FROM shared.events WHERE type = 'order.filled'`).Scan(&txID, &txURL)
	if err != nil || txID != "0xfeed" || txURL != "https://hashscan.io/testnet/transaction/0xfeed" {
		t.Fatalf("filled %q %q %v", txID, txURL, err)
	}
	order, _ := ledger.GetOrder(ctx, pool, *res.OrderID)
	if order.Status != ledger.StatusFilled || order.Venue != trade.VenueHerdr || order.Type != trade.Swap {
		t.Fatalf("order %+v", order)
	}
	if countEvents(pool, FundTrade) != 1 {
		t.Fatal("no fund.trade event")
	}
}

func TestSyncFailureBlocksTrade(t *testing.T) {
	e, _, chain, syncer, pool := liveEngine(t)
	syncer.err = errors.New("pricebot down")
	res, err := e.Propose(context.Background(), buyNVDA())
	if !errors.Is(err, ErrPriceSync) || len(chain.trades) != 0 {
		t.Fatalf("propose %+v %v trades %d", res, err, len(chain.trades))
	}
	order, _ := ledger.GetOrder(context.Background(), pool, *res.OrderID)
	if order.Status != ledger.StatusFailed || countEvents(pool, FundSyncFailed) != 1 {
		t.Fatalf("order %s", order.Status)
	}
}

func TestSettleLoopOnlySettlesPendingVaults(t *testing.T) {
	desk, chain, syncer := newDesk(t, exectest.Pool(t))
	chain.funds = []common.Address{vaultA, vaultB}
	pendingState := vaultState("5000000", fund.NewPending(big.NewInt(2_000_000), big.NewInt(0), 1))
	pendingState.Holdings = append(pendingState.Holdings, fund.Holding{Symbol: "hNVDA", Units: "10"}, fund.Holding{Symbol: "hBTC", Units: "0"})
	chain.states[vaultB] = pendingState
	settled, err := desk.SettlePending(context.Background())
	if err != nil || len(settled) != 1 || len(chain.settled) != 1 || chain.settled[0] != vaultB {
		t.Fatalf("settled %+v chain %v err %v", settled, chain.settled, err)
	}
	if len(syncer.calls) != 1 || len(syncer.calls[0]) != 1 || syncer.calls[0][0] != "hNVDA" {
		t.Fatalf("synced %v", syncer.calls)
	}
	if settled[0].NAVUSD != "1000" || settled[0].TxURL != "https://hashscan.io/testnet/transaction/0x5e77" || countEvents(desk.DB, FundSettled) != 1 {
		t.Fatalf("view %+v", settled[0])
	}
}

func TestSettleFailsClosedWhenSyncFails(t *testing.T) {
	desk, chain, syncer := newDesk(t, exectest.Pool(t))
	chain.states[vaultA] = fund.State{Holdings: []fund.Holding{{Symbol: "hNVDA", Units: "10"}}}
	syncer.err = errors.New("down")
	if _, err := desk.SettleActive(context.Background()); !errors.Is(err, ErrPriceSync) || len(chain.settled) != 0 {
		t.Fatalf("err %v settled %v", err, chain.settled)
	}
}

func TestCreateDefaultsAndSavesVault(t *testing.T) {
	desk, chain, _ := newDesk(t, exectest.Pool(t))
	view, err := desk.Create(context.Background(), CreateRequest{Name: "Herdr Alpha", Symbol: "HALPHA"})
	if err != nil || view.Vault != vaultB.Hex() {
		t.Fatalf("create %+v %v", view, err)
	}
	p := chain.created[0]
	if len(p.AllowedAssets) != 2 || p.TVLCap.String() != "1000000000000" || p.MaxTradeBps != 2000 || p.Executor != chain.Address() {
		t.Fatalf("params %+v", p)
	}
	if saved, _ := desk.Setting.FundVault(context.Background()); saved != vaultB.Hex() || countEvents(desk.DB, FundCreated) != 1 {
		t.Fatalf("saved %q", saved)
	}
	if _, err := desk.Create(context.Background(), CreateRequest{Name: "x", Symbol: "X", AllowedAssets: []string{"hDOGE"}}); !errors.Is(err, ErrInvalidFund) {
		t.Fatalf("unknown asset %v", err)
	}
}

func countEvents(pool *pgxpool.Pool, typ string) int {
	var n int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM shared.events WHERE type = $1`, typ).Scan(&n)
	return n
}
