package marketdata

import (
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/redisx"
)

func saucerFixture(t *testing.T) *SaucerSwap {
	t.Helper()
	srv := fixtureServer(t, map[string]string{
		"GET /tokens":   "saucerswap_tokens.json",
		"GET /v2/pools": "saucerswap_pools.json",
	})
	return &SaucerSwap{URL: srv.URL, HTTP: srv.Client()}
}

func fakeQuoter(t *testing.T, amountOut int64) (*Quoter, *[]string) {
	t.Helper()
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params []json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var call struct{ To, Data string }
		_ = json.Unmarshal(req.Params[0], &call)
		calls = append(calls, call.Data)
		word := strings.Repeat("0", 64) + big.NewInt(amountOut).Text(16)
		result := "0x" + word[len(word)-64:] + strings.Repeat("0", 64*3)
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"` + result + `"}`))
	}))
	t.Cleanup(srv.Close)
	return &Quoter{RPC: staticSetting(srv.URL), Address: QUOTER_V2_ADDRESS, HTTP: srv.Client()}, &calls
}

func TestSaucerSwapTicks(t *testing.T) {
	ticks, err := saucerFixture(t).Ticks(context.Background(), []string{"HBAR", "BTC"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ticks) != 1 || ticks[0].Asset != "HBAR" || ticks[0].Px != "0.04851141" {
		t.Fatalf("ticks %+v", ticks)
	}
}

func TestSaucerSwapPoolsForPair(t *testing.T) {
	pools, err := saucerFixture(t).PoolsFor(context.Background(), "HBAR", "USDC")
	if err != nil {
		t.Fatal(err)
	}
	if len(pools) != 1 || pools[0].FeeBps != 15 || pools[0].Liquidity == "" {
		t.Fatalf("pools %+v", pools)
	}
	if !strings.HasPrefix(pools[0].Px, "0.048") {
		t.Fatalf("HBAR in USDC px %s", pools[0].Px)
	}
	reversed, _ := saucerFixture(t).PoolsFor(context.Background(), "USDC", "HBAR")
	if !strings.HasPrefix(reversed[0].Px, "20.") {
		t.Fatalf("USDC in HBAR px %s", reversed[0].Px)
	}
}

func TestSaucerSwapQuoteUsesQuoterV2(t *testing.T) {
	quoter, calls := fakeQuoter(t, 2_000_000)
	ss := saucerFixture(t)
	ss.Quoter = quoter
	quote, err := ss.Quote(context.Background(), "HBAR", "USDC", "100000000")
	if err != nil {
		t.Fatal(err)
	}
	if quote.AmountOut != "2000000" || quote.DecimalsOut != 6 {
		t.Fatalf("quote %+v", quote)
	}
	data := (*calls)[0]
	whbar, usdc := "0000000000000000000000000000000000000000000000000000000000163b5a", "000000000000000000000000000000000000000000000000000000000006f89a"
	if !strings.HasPrefix(data, "0xc6a5026a"+whbar+usdc) {
		t.Fatalf("calldata %s", data)
	}
}

func TestPoolsAndQuoteEndpoints(t *testing.T) {
	quoter, _ := fakeQuoter(t, 2_000_000)
	ss := saucerFixture(t)
	ss.Quoter = quoter
	mux := newMux(&API{SaucerSwap: ss})

	var pools poolsResponse
	if code := getBody(t, mux, "/pools?pair=HBAR-USDC", &pools); code != http.StatusOK || len(pools.Pools) != 1 || pools.Source != VenueSaucerSwap {
		t.Fatalf("pools %d %+v", code, pools)
	}
	var quote Quote
	if code := getBody(t, mux, "/quote?venue=saucerswap&in=HBAR&out=USDC&amount=100000000", &quote); code != http.StatusOK || quote.AmountOut != "2000000" {
		t.Fatalf("quote %d %+v", code, quote)
	}
	var bad errorBody
	if code := getBody(t, mux, "/quote?venue=nope&in=HBAR&out=USDC&amount=1", &bad); code != http.StatusBadRequest || bad.Error.Code != "bad_venue" {
		t.Fatalf("bad venue %d %+v", code, bad)
	}
}

func TestSaucerSwapQuoteUnknownToken(t *testing.T) {
	quoter, _ := fakeQuoter(t, 1)
	ss := saucerFixture(t)
	ss.Quoter = quoter
	if _, err := ss.Quote(context.Background(), "HBAR", "NOPE", "1"); err == nil {
		t.Fatal("want error")
	}
}

func TestSaucerSwapTicksPropagateUpstreamErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	if _, err := (&SaucerSwap{URL: srv.URL, HTTP: srv.Client()}).Ticks(context.Background(), []string{"HBAR"}); err == nil {
		t.Fatal("want upstream error")
	}
}

func TestSaucerSwapCacheDoesNotBlockWaitersPastTheirDeadline(t *testing.T) {
	release := make(chan struct{})
	var hits atomic.Int32
	body := fixture(t, "saucerswap_tokens.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		<-release
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	ss := &SaucerSwap{URL: srv.URL, HTTP: srv.Client()}
	go func() { _, _ = ss.allTokens(context.Background()) }()
	time.Sleep(50 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := ss.allTokens(ctx); err == nil || time.Since(started) > time.Second {
		t.Fatalf("waiter blocked %v err %v", time.Since(started), err)
	}
	if hits.Load() != 1 {
		t.Fatalf("upstream hits %d want 1 shared load", hits.Load())
	}
}

func staticSetting(value string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return value, nil }
}

func TestQuoterReadsRPCPerCallAndNeverLeaksIt(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"contract is blacklisted"}`))
	}))
	t.Cleanup(srv.Close)
	rpc := srv.URL + "/v1/secret-key-1"
	quoter := &Quoter{RPC: func(context.Context) (string, error) { return rpc, nil }, Address: QUOTER_V2_ADDRESS, HTTP: srv.Client()}
	_, err := quoter.QuoteExactInputSingle(context.Background(), "0x1", "0x2", big.NewInt(1), 1500)
	if err == nil || strings.Contains(err.Error(), "secret-key") || !strings.Contains(err.Error(), "blacklisted") {
		t.Fatalf("err %v", err)
	}
	rpc = srv.URL + "/v1/secret-key-2"
	_, _ = quoter.QuoteExactInputSingle(context.Background(), "0x1", "0x2", big.NewInt(1), 1500)
	if len(paths) != 2 || paths[1] != "/v1/secret-key-2" {
		t.Fatalf("rpc not re-read per call: %v", paths)
	}
}

func TestOneFailedDEXPollKeepsPriceFresh(t *testing.T) {
	if DEX_TICK_INTERVAL+HTTP_TIMEOUT >= redisx.PRICE_TTL {
		t.Fatalf("poll %s + timeout %s must stay under price ttl %s", DEX_TICK_INTERVAL, HTTP_TIMEOUT, redisx.PRICE_TTL)
	}
}
