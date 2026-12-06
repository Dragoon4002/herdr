package marketdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/redisx/redistest"
)

var testAssets = []string{"HBAR", "BTC", "ETH"}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func fixtureServer(t *testing.T, routes map[string]string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	for route, file := range routes {
		body := fixture(t, file)
		mux.HandleFunc(route, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) })
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func pricesByAsset(ticks []redisx.Tick) map[string]string {
	out := map[string]string{}
	for _, tick := range ticks {
		out[tick.Asset] = tick.Px
	}
	return out
}

func TestBinanceTicks(t *testing.T) {
	srv := fixtureServer(t, map[string]string{"GET /api/v3/ticker/price": "binance_ticker.json"})
	ticks, err := Binance{SpotURL: srv.URL, HTTP: srv.Client()}.Ticks(context.Background(), testAssets)
	if err != nil {
		t.Fatal(err)
	}
	got := pricesByAsset(ticks)
	if got["HBAR"] != "0.04862000" || got["BTC"] != "44059.68000000" || len(got) != 3 {
		t.Fatalf("ticks %v", got)
	}
	if ticks[0].Venue != VenueBinance || ticks[0].TS.IsZero() {
		t.Fatalf("tick %+v", ticks[0])
	}
}

func TestHyperliquidTicksOnlyRequestedAssets(t *testing.T) {
	srv := fixtureServer(t, map[string]string{"POST /info": "hyperliquid_allmids.json"})
	ticks, err := Hyperliquid{URL: srv.URL, HTTP: srv.Client()}.Ticks(context.Background(), testAssets)
	if err != nil {
		t.Fatal(err)
	}
	got := pricesByAsset(ticks)
	if got["HBAR"] != "0.048603" || len(got) != 3 {
		t.Fatalf("ticks %v", got)
	}
}

func TestPublishTicksSetsPriceKeys(t *testing.T) {
	rdb := redistest.Start(t)
	srv := fixtureServer(t, map[string]string{"GET /api/v3/ticker/price": "binance_ticker.json"})
	source := Binance{SpotURL: srv.URL, HTTP: srv.Client()}
	ctx := context.Background()
	if err := publishTicks(ctx, rdb, source, testAssets); err != nil {
		t.Fatal(err)
	}
	tick, err := redisx.LatestPrice(ctx, rdb, VenueBinance, "HBAR")
	if err != nil || tick.Px != "0.04862000" {
		t.Fatalf("latest %+v %v", tick, err)
	}
}
