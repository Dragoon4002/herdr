package marketdata

import (
	"context"
	"net/http"
	"testing"

	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/redisx/redistest"
)

func TestBinanceFunding(t *testing.T) {
	srv := fixtureServer(t, map[string]string{
		"GET /fapi/v1/premiumIndex": "binance_premium.json",
		"GET /fapi/v1/openInterest": "binance_oi.json",
	})
	rows, err := Binance{FuturesURL: srv.URL, HTTP: srv.Client()}.Funding(context.Background(), []string{"HBAR"})
	if err != nil {
		t.Fatal(err)
	}
	want := Funding{Symbol: "HBAR", Venue: VenueBinance, Rate: "0.00005485", OI: "402305155", Mark: "0.04860751", Index: "0.04860794"}
	got := rows[0]
	got.TS = want.TS
	if len(rows) != 1 || got != want {
		t.Fatalf("rows %+v", rows)
	}
}

func TestHyperliquidFundingNormalisedTo8h(t *testing.T) {
	srv := fixtureServer(t, map[string]string{"POST /info": "hyperliquid_meta.json"})
	rows, err := Hyperliquid{URL: srv.URL, HTTP: srv.Client()}.Funding(context.Background(), []string{"HBAR", "BTC"})
	if err != nil {
		t.Fatal(err)
	}
	bySymbol := map[string]Funding{}
	for _, r := range rows {
		bySymbol[r.Symbol] = r
	}
	hbar := bySymbol["HBAR"]
	if len(rows) != 2 || hbar.Mark == "" || hbar.Index == "" || hbar.OI == "" || hbar.TS.IsZero() {
		t.Fatalf("rows %+v", rows)
	}
	if got := per8h("0.0000125"); got != "0.0001" {
		t.Fatalf("per8h %s", got)
	}
}

func TestFundingStoredPublishedAndServed(t *testing.T) {
	pool, rdb := setupDB(t), redistest.Start(t)
	ctx := context.Background()
	srv := fixtureServer(t, map[string]string{
		"GET /fapi/v1/premiumIndex": "binance_premium.json",
		"GET /fapi/v1/openInterest": "binance_oi.json",
	})
	sub := rdb.PSubscribe(ctx, redisx.FundingChannel("*", "HBAR"))
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatal(err)
	}
	source := Binance{FuturesURL: srv.URL, HTTP: srv.Client()}
	if err := syncFunding(ctx, pool, rdb, source, []string{"HBAR"}); err != nil {
		t.Fatal(err)
	}
	if msg, err := sub.ReceiveMessage(ctx); err != nil || msg.Channel != "funding.binance.HBAR" {
		t.Fatalf("published %v %v", msg, err)
	}
	var body fundingResponse
	code := getBody(t, newMux(&API{DB: pool, Redis: rdb}), "/funding?symbol=HBAR", &body)
	if code != http.StatusOK || len(body.Rows) != 1 || body.Rows[0].Rate != "0.00005485" {
		t.Fatalf("funding %d %+v", code, body)
	}
}
