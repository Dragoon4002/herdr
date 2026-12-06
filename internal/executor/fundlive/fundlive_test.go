package fundlive_test

import (
	"context"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/executor/engine"
	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/fundlive"
	"github.com/snehendu098/herdr/internal/executor/fundlive/fundtest"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/fund"
	"github.com/snehendu098/herdr/internal/money"
)

func TestTokenUnitsRescalesToTokenDecimals(t *testing.T) {
	order := ledger.Order{Amount: "1500000", Decimals: 6}
	if got := fundlive.TokenUnits(order, fund.Token{Decimals: 18}).String(); got != "1500000000000000000" {
		t.Fatalf("up %s", got)
	}
	order = ledger.Order{Amount: "10000000", Decimals: 6}
	if got := fundlive.TokenUnits(order, fund.Token{Decimals: 6}).String(); got != "10000000" {
		t.Fatalf("same %s", got)
	}
}

func TestDecisionKey(t *testing.T) {
	id := int64(42)
	if fundlive.DecisionKey(ledger.Order{ID: 7, DecisionID: &id}) != "42" || fundlive.DecisionKey(ledger.Order{ID: 7}) != "order-7" {
		t.Fatal("decision key")
	}
}

func TestOffchainQuoteChargesVenueFee(t *testing.T) {
	got := fundlive.OffchainQuote(money.MustParse("135", 6), big.NewRat(1, 1), big.NewRat(135, 1), 18)
	if got.String() != "0.999" {
		t.Fatalf("got %s", got)
	}
}

func TestMinOutAppliesSlippageLimit(t *testing.T) {
	if got := trade.MinOut(big.NewInt(1_000_000), 100); got.Int64() != 990_000 {
		t.Fatalf("got %s", got)
	}
}

func liveEngine(t *testing.T) (*engine.Engine, *fundtest.Chain, *fundtest.Sync, *pgxpool.Pool) {
	pool := exectest.Pool(t)
	if err := policy.GoLive(context.Background(), pool, "user", policy.GO_LIVE_PHRASE); err != nil {
		t.Fatal(err)
	}
	desk, chain, syncer := fundtest.NewDesk(pool)
	prices := fundlive.Prices{Next: fundtest.StalePrices{}, Desk: desk}
	e := &engine.Engine{DB: pool, Prices: prices, Quotes: fundlive.Quotes{Prices: prices, Desk: desk}, Live: desk, Now: time.Now,
		Cfg: engine.Config{OracleVenues: []string{"pyth"}, FundAssets: desk.Tokens.Symbols()}}
	return e, chain, syncer, pool
}

func buyNVDA() trade.Action {
	id := int64(42)
	return trade.Action{Type: trade.StockSwap, Venue: trade.VenueSodax, AssetIn: "hUSDC", AssetOut: "hNVDA",
		Amount: "10000000", Decimals: 6, Stop: "120", Source: "committee", PUp: "0.8", DecisionID: &id}
}

func TestTestnetLiveTradesThroughVault(t *testing.T) {
	e, chain, syncer, pool := liveEngine(t)
	ctx := context.Background()
	res, err := e.Propose(ctx, buyNVDA())
	if err != nil || res.Result != engine.ResultExecuted {
		t.Fatalf("propose %+v %v", res, err)
	}
	if len(chain.Trades) != 1 || len(syncer.Calls) != 1 || len(syncer.Calls[0]) != 1 || syncer.Calls[0][0] != "hNVDA" {
		t.Fatalf("trades %+v syncs %v", chain.Trades, syncer.Calls)
	}
	call := chain.Trades[0]
	if call.Vault != fundtest.VaultA || call.In != fundtest.USDC || call.Out != fundtest.NVDA || call.AmountIn.String() != "10000000" ||
		call.MinOut.Cmp(trade.MinOut(chain.Quoted, 100)) != 0 || call.ID != fund.DecisionID("42") {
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
	if countEvents(pool, fundlive.FundTrade) != 1 {
		t.Fatal("no fund.trade event")
	}
}

func TestSyncFailureBlocksTrade(t *testing.T) {
	e, chain, syncer, pool := liveEngine(t)
	syncer.Err = errors.New("pricebot down")
	res, err := e.Propose(context.Background(), buyNVDA())
	if !errors.Is(err, fundlive.ErrPriceSync) || len(chain.Trades) != 0 {
		t.Fatalf("propose %+v %v trades %d", res, err, len(chain.Trades))
	}
	order, _ := ledger.GetOrder(context.Background(), pool, *res.OrderID)
	if order.Status != ledger.StatusFailed || countEvents(pool, fundlive.FundSyncFailed) != 1 {
		t.Fatalf("order %s", order.Status)
	}
}

func TestSettleLoopOnlySettlesPendingVaults(t *testing.T) {
	desk, chain, syncer := fundtest.NewDesk(exectest.Pool(t))
	chain.Vaults = []common.Address{fundtest.VaultA, fundtest.VaultB}
	pending := fundtest.VaultState("5000000", fund.NewPending(big.NewInt(2_000_000), big.NewInt(0), 1))
	pending.Holdings = append(pending.Holdings, fund.Holding{Symbol: "hNVDA", Units: "10"}, fund.Holding{Symbol: "hBTC", Units: "0"})
	chain.States[fundtest.VaultB] = pending
	settled, err := desk.SettlePending(context.Background())
	if err != nil || len(settled) != 1 || len(chain.Settled) != 1 || chain.Settled[0] != fundtest.VaultB {
		t.Fatalf("settled %+v chain %v err %v", settled, chain.Settled, err)
	}
	if len(syncer.Calls) != 1 || len(syncer.Calls[0]) != 1 || syncer.Calls[0][0] != "hNVDA" {
		t.Fatalf("synced %v", syncer.Calls)
	}
	if settled[0].NAVUSD != "1000" || settled[0].TxURL != "https://hashscan.io/testnet/transaction/0x5e77" || countEvents(desk.DB, fundlive.FundSettled) != 1 {
		t.Fatalf("view %+v", settled[0])
	}
}

func TestSettleFailsClosedWhenSyncFails(t *testing.T) {
	desk, chain, syncer := fundtest.NewDesk(exectest.Pool(t))
	chain.States[fundtest.VaultA] = fund.State{Holdings: []fund.Holding{{Symbol: "hNVDA", Units: "10"}}}
	syncer.Err = errors.New("down")
	if _, err := desk.SettleActive(context.Background()); !errors.Is(err, fundlive.ErrPriceSync) || len(chain.Settled) != 0 {
		t.Fatalf("err %v settled %v", err, chain.Settled)
	}
}

func TestCreateDefaultsAndSavesVault(t *testing.T) {
	desk, chain, _ := fundtest.NewDesk(exectest.Pool(t))
	ctx := context.Background()
	view, err := desk.Create(ctx, fundlive.CreateRequest{Name: "Herdr Alpha", Symbol: "HALPHA"})
	if err != nil || view.Vault != fundtest.VaultB.Hex() {
		t.Fatalf("create %+v %v", view, err)
	}
	p := chain.Created[0]
	if len(p.AllowedAssets) != 2 || p.TVLCap.String() != "1000000000000" || p.MaxTradeBps != 2000 || p.Executor != chain.Address() {
		t.Fatalf("params %+v", p)
	}
	if saved, _ := desk.Setting.FundVault(ctx); saved != fundtest.VaultB.Hex() || countEvents(desk.DB, fundlive.FundCreated) != 1 {
		t.Fatalf("saved %q", saved)
	}
	if _, err := desk.Create(ctx, fundlive.CreateRequest{Name: "x", Symbol: "X", AllowedAssets: []string{"hDOGE"}}); !errors.Is(err, fundlive.ErrInvalidFund) {
		t.Fatalf("unknown asset %v", err)
	}
}

func countEvents(pool *pgxpool.Pool, typ string) int {
	var n int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM shared.events WHERE type = $1`, typ).Scan(&n)
	return n
}

type venuePrices map[string]*big.Rat

func (v venuePrices) Price(_ context.Context, asset string, venues []string) riskgate.Price {
	for _, venue := range venues {
		if px, ok := v[venue+":"+asset]; ok {
			return riskgate.Price{Px: px}
		}
	}
	return riskgate.Price{Stale: true}
}

func TestHTokenPricesFromMarketDataTicks(t *testing.T) {
	desk, _, _ := fundtest.NewDesk(exectest.Pool(t))
	prices := fundlive.Prices{Next: venuePrices{"hyperliquid:hNVDA": big.NewRat(123, 1)}, Desk: desk}
	got := prices.Price(context.Background(), "hNVDA", []string{trade.VenueHerdr, trade.VenueSaucerSwap})
	if got.Stale || got.Px == nil || got.Px.Cmp(big.NewRat(123, 1)) != 0 {
		t.Fatalf("got %+v", got)
	}
}
