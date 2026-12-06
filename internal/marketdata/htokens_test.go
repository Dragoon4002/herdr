package marketdata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Hyperliquid serves every info type on POST /info, so the fixture is chosen by the request body.
func hyperliquidServer(t *testing.T) *httptest.Server {
	t.Helper()
	files := map[string]string{"allMids": "hyperliquid_allmids.json", "metaAndAssetCtxs": "hyperliquid_xyz.json"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Type, Dex string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Type == "metaAndAssetCtxs" && body.Dex != XYZ_DEX {
			http.Error(w, "dex", http.StatusBadRequest)
			return
		}
		_, _ = w.Write(fixture(t, files[body.Type]))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestHyperliquidQuotesMergeMidsAndXyzMarks(t *testing.T) {
	srv := hyperliquidServer(t)
	quotes, err := Hyperliquid{URL: srv.URL, HTTP: srv.Client()}.quotes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if quotes["BTC"] != "44061.5" || quotes["xyz:NVDA"] != "135.07" || quotes["xyz:XYZ100"] != "26847.0" {
		t.Fatalf("quotes %v", quotes)
	}
	if _, ok := quotes["xyz:AAPL"]; ok {
		t.Fatal("empty markPx must be skipped")
	}
}

func TestHTokenFeedMapsSymbols(t *testing.T) {
	srv := hyperliquidServer(t)
	feed := HTokenFeed{Hyperliquid: Hyperliquid{URL: srv.URL, HTTP: srv.Client()}, Tokens: defaultHTokens}
	ticks, err := feed.Ticks(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := pricesByAsset(ticks)
	want := map[string]string{"hUSDC": "1", "hBTC": "44061.5", "hHBAR": "0.048603", "hNVDA": "135.07", "hSP500": "7274.3", "hNDX": "26847.0"}
	for symbol, px := range want {
		if got[symbol] != px {
			t.Fatalf("%s = %q, want %q (all %v)", symbol, got[symbol], px, got)
		}
	}
	if _, ok := got["hAAPL"]; ok || ticks[0].Venue != VenueHyperliquid {
		t.Fatalf("ticks %+v", ticks)
	}
}

func TestHyperliquidCandleKeepsOpenTime(t *testing.T) {
	body := `[{"t":1778558400000,"T":1778561999999,"s":"xyz:NVDA","i":"1h","o":"218.35","c":"217.65","h":"218.54","l":"217.65","v":"1625.278","n":769}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
	t.Cleanup(srv.Close)
	feed := HTokenFeed{Hyperliquid: Hyperliquid{URL: srv.URL, HTTP: srv.Client()}, Tokens: defaultHTokens}
	candles, err := feed.Candles(context.Background(), "hNVDA", "1h", time.Time{})
	if err != nil || len(candles) != 1 {
		t.Fatal(candles, err)
	}
	if !candles[0].TS.Equal(time.UnixMilli(1778558400000)) || candles[0].C != "217.65" {
		t.Fatalf("candle %+v", candles[0])
	}
	if none, _ := feed.Candles(context.Background(), HUSDC, "1h", time.Time{}); none != nil {
		t.Fatal("hUSDC has no candles")
	}
}

func TestLoadDeploymentsMissingFileUsesDefaultUniverse(t *testing.T) {
	d, err := LoadDeployments(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || len(d.Tokens) != len(defaultHTokens) || HasAddress(d.Oracle) {
		t.Fatalf("%+v %v", d, err)
	}
}

func TestLoadDeploymentsFillsMissingAddressAndSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "testnet.json")
	raw := `{"oracle":"0xabc","pricesTopic":"0.0.7","tokens":[{"symbol":"hNVDA","decimals":18,"kind":"stock"},{"symbol":"hBTC","address":"0x0000000000000000000000000000000000000000","source":"BTC"}]}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := LoadDeployments(path)
	if err != nil {
		t.Fatal(err)
	}
	nvda, _ := d.Token("hNVDA")
	btc, _ := d.Token("hBTC")
	if nvda.Source != "xyz:NVDA" || nvda.Address != ZERO_ADDRESS || HasAddress(btc.Address) || d.PricesTopic != "0.0.7" {
		t.Fatalf("%+v", d)
	}
}

func TestMatchesKindListsIndicesWithStocks(t *testing.T) {
	if !matchesKind(KIND_INDEX, "stock") || matchesKind("crypto", "stock") || !matchesKind("crypto", "") {
		t.Fatal("kind filter")
	}
}
