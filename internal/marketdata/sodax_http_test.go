package marketdata

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"
)

func TestSodaxEndpoints(t *testing.T) {
	catalog, fake, pool := newCatalogFixture(t)
	if err := catalog.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	mux := newMux(&API{DB: pool, Sodax: catalog.Sodax})

	var stocks tokensResponse
	getBody(t, mux, "/stocks", &stocks)
	if len(stocks.Tokens) != 2 || stocks.MarketOpen == nil || stocks.Source != VenueSodax {
		t.Fatalf("stocks %+v", stocks)
	}
	nvda := stocks.Tokens[1]
	if nvda.Symbol != "NVDA" || nvda.TokenID != "0.0.10839711" || !slices.Equal(nvda.TradableQuotes, []string{"HBAR", "USDC"}) {
		t.Fatalf("nvda %+v", nvda)
	}
	var native tokensResponse
	getBody(t, mux, "/sodax/tokens?kind=native", &native)
	if len(native.Tokens) != 1 || native.Tokens[0].Symbol != "HBAR" {
		t.Fatalf("native %+v", native)
	}

	var pairs pairsResponse
	if code := getBody(t, mux, "/pairs?venue=sodax", &pairs); code != http.StatusOK || len(pairs.Pairs) != 18 || !isUTC(pairs.Pairs[0].LastQuoteAt) || !isUTC(pairs.TS) {
		t.Fatalf("pairs %d %d", code, len(pairs.Pairs))
	}

	var quote Quote
	if code := getBody(t, mux, "/quote?venue=sodax&in=USDC&out=NVDA&amount=1000000", &quote); code != http.StatusOK || quote.AmountOut != "12345" || quote.DecimalsOut != 8 {
		t.Fatalf("quote %d %+v", code, quote)
	}
	var bad errorBody
	if code := getBody(t, mux, "/quote?venue=sodax&in=AAPL&out=NVDA&amount=1", &bad); code != http.StatusUnprocessableEntity || bad.Error.Code != "pair_unsupported" {
		t.Fatalf("stock-stock %d %+v", code, bad)
	}
	fake.ethHasPath = true
	if code := getBody(t, mux, "/quote?venue=sodax&in=ETH&out=USDC&amount=1", &bad); code != http.StatusUnprocessableEntity || bad.Error.Code != "no_path" {
		t.Fatalf("no path %d %+v", code, bad)
	}
	if code := getBody(t, mux, "/quote?venue=sodax&in=bnUSD&out=USDC&amount=1", &bad); code != http.StatusUnprocessableEntity || bad.Error.Code != "quote_rejected" {
		t.Fatalf("too low %d %+v", code, bad)
	}
}

func TestStockMarketHours(t *testing.T) {
	cases := []struct {
		at   string
		open bool
	}{
		{"2026-12-07T00:59:00Z", false}, // Mon 01:59 CET
		{"2026-12-07T01:00:00Z", true},  // Mon 02:00 CET
		{"2026-12-11T12:00:00Z", true},  // Fri
		{"2026-12-12T00:59:00Z", true},  // Sat 01:59 CET
		{"2026-12-12T01:00:00Z", false}, // Sat 02:00 CET
		{"2026-12-13T12:00:00Z", false}, // Sun
		{"2026-07-05T23:59:00Z", false}, // Mon 01:59 CEST
		{"2026-07-06T00:00:00Z", true},  // Mon 02:00 CEST
		{"2026-07-10T23:59:00Z", true},  // Sat 01:59 CEST
		{"2026-07-11T00:00:00Z", false}, // Sat 02:00 CEST
	}
	for _, c := range cases {
		at, _ := time.Parse(time.RFC3339, c.at)
		if got := stockMarketOpen(at); got != c.open {
			t.Errorf("%s: open %v want %v", c.at, got, c.open)
		}
	}
}
