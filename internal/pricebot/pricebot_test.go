package pricebot

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"

	"github.com/snehendu098/herdr/internal/marketdata"
)

type fakeChain struct {
	onchain map[common.Address]*big.Int
	posted  map[common.Address]*big.Int
	calls   int
	err     error
}

func (f *fakeChain) Price(_ context.Context, asset common.Address) (*big.Int, error) {
	if px, ok := f.onchain[asset]; ok {
		return px, nil
	}
	return new(big.Int), nil
}

func (f *fakeChain) SetPrices(_ context.Context, assets []common.Address, prices []*big.Int) (Receipt, error) {
	f.calls++
	if f.err != nil {
		return Receipt{}, f.err
	}
	f.posted = map[common.Address]*big.Int{}
	for i, a := range assets {
		f.posted[a] = prices[i]
	}
	return Receipt{TxHash: "0xfeed", FeeWei: big.NewInt(500_000_000_000_000_000)}, nil
}

type recordingHCS struct {
	topic string
	msg   any
}

func (r *recordingHCS) Publish(_ context.Context, topic string, msg any) error {
	r.topic, r.msg = topic, msg
	return nil
}

var (
	addrNVDA = common.HexToAddress("0x01")
	addrBTC  = common.HexToAddress("0x02")
	addrUSDC = common.HexToAddress("0x03")
)

func testBot(chain *fakeChain, hcs HCSPublisher) *Bot {
	deployments := marketdata.Deployments{Oracle: "0x09", PricesTopic: "0.0.42", Tokens: []marketdata.HToken{
		{Symbol: "hUSDC", Address: addrUSDC.Hex()},
		{Symbol: "hNVDA", Address: addrNVDA.Hex(), Source: "xyz:NVDA"},
		{Symbol: "hBTC", Address: addrBTC.Hex(), Source: "BTC"},
		{Symbol: "hTSLA", Address: marketdata.ZERO_ADDRESS, Source: "xyz:TSLA"},
	}}
	live := map[string]string{"hNVDA": "135.07", "hBTC": "50000", "hTSLA": "409.68"}
	prices := func(_ context.Context, symbol string) (string, error) {
		if px, ok := live[symbol]; ok {
			return px, nil
		}
		return "", errors.New("stale")
	}
	return &Bot{Chain: chain, Prices: prices, HCS: hcs, Deployments: deployments}
}

func price8(s string) *big.Int {
	px, _ := toPrice8(s)
	return px
}

func TestSyncPostsRequestedSymbolsSkippingUSDC(t *testing.T) {
	chain := &fakeChain{}
	hcs := &recordingHCS{}
	res, err := testBot(chain, hcs).SyncPrices(context.Background(), []string{"hUSDC", "hNVDA"})
	if err != nil {
		t.Fatal(err)
	}
	if len(chain.posted) != 1 || chain.posted[addrNVDA].Cmp(big.NewInt(13_507_000_000)) != 0 {
		t.Fatalf("posted %v", chain.posted)
	}
	if res.Tx != "0xfeed" || res.Prices["hNVDA"] != "135.07" || res.FeeHBAR != "0.5" {
		t.Fatalf("result %+v", res)
	}
	msg := hcs.msg.(pxMessage)
	if hcs.topic != "0.0.42" || msg.T != "px" || msg.Tx != "0xfeed" || msg.Px["hNVDA"] != "135.07" {
		t.Fatalf("hcs %s %+v", hcs.topic, msg)
	}
}

func TestSyncEmptyListPostsEveryDeployedToken(t *testing.T) {
	chain := &fakeChain{}
	if _, err := testBot(chain, nil).Sync(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(chain.posted) != 2 || chain.posted[addrBTC] == nil || chain.posted[addrNVDA] == nil {
		t.Fatalf("posted %v", chain.posted)
	}
}

func TestSyncOnlyUSDCSendsNoTx(t *testing.T) {
	chain := &fakeChain{}
	tx, err := testBot(chain, nil).Sync(context.Background(), []string{"hUSDC"})
	if err != nil || tx != "" || chain.calls != 0 {
		t.Fatalf("tx %q err %v calls %d", tx, err, chain.calls)
	}
}

func TestSyncClampsJumpsToOracleGuard(t *testing.T) {
	chain := &fakeChain{onchain: map[common.Address]*big.Int{addrBTC: price8("40000"), addrNVDA: price8("200")}}
	res, err := testBot(chain, nil).SyncPrices(context.Background(), []string{"hBTC", "hNVDA"})
	if err != nil {
		t.Fatal(err)
	}
	if chain.posted[addrBTC].Cmp(price8("43800")) != 0 || chain.posted[addrNVDA].Cmp(price8("181")) != 0 {
		t.Fatalf("posted %v", chain.posted)
	}
	if len(res.Clamped) != 2 {
		t.Fatalf("clamped %v", res.Clamped)
	}
}

func TestClampStepPassesSmallMovesAndFirstPost(t *testing.T) {
	if px, clamped := clampStep(price8("105"), price8("100")); clamped || px.Cmp(price8("105")) != 0 {
		t.Fatal("5% move must pass")
	}
	if px, clamped := clampStep(price8("1000"), new(big.Int)); clamped || px.Cmp(price8("1000")) != 0 {
		t.Fatal("first post must pass")
	}
}

func TestSyncErrors(t *testing.T) {
	chain := &fakeChain{}
	bot := testBot(chain, nil)
	if _, err := bot.Sync(context.Background(), []string{"hDOGE"}); !errors.Is(err, ErrUnknownSymbol) {
		t.Fatalf("unknown: %v", err)
	}
	bot.Prices = func(context.Context, string) (string, error) { return "", errors.New("stale") }
	if _, err := bot.Sync(context.Background(), []string{"hBTC"}); !errors.Is(err, ErrNoPrice) || chain.calls != 0 {
		t.Fatalf("stale: %v", err)
	}
}

func TestSpentAccumulatesAcrossSyncs(t *testing.T) {
	bot := testBot(&fakeChain{}, nil)
	for range 3 {
		if _, err := bot.Sync(context.Background(), []string{"hBTC"}); err != nil {
			t.Fatal(err)
		}
	}
	if st := bot.status(""); st.SpentHBAR != "1.5" || st.Syncs != 3 || st.Last.Tx != "0xfeed" {
		t.Fatalf("status %+v", st)
	}
}

func TestSyncEndpoint(t *testing.T) {
	mux := http.NewServeMux()
	(&API{Bot: testBot(&fakeChain{}, nil)}).Routes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/pricebot/sync", strings.NewReader(`{"symbols":["hUSDC","hNVDA"]}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"hNVDA":"135.07"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	disabled := http.NewServeMux()
	(&API{Bot: testBot(&fakeChain{}, nil), Reason: "no key"}).Routes(disabled)
	rec = httptest.NewRecorder()
	disabled.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/pricebot/sync", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled %d", rec.Code)
	}
}

func TestNewEVMOracleHidesKeyInError(t *testing.T) {
	_, err := NewEVMOracle(nil, common.Address{}, "0xnotakey-secret", TESTNET_CHAIN_ID)
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("err %v", err)
	}
}
