package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStockMarketOpenReadsMarketDataFlag(t *testing.T) {
	bodies := map[string]string{"/open": `{"market_open":true}`, "/closed": `{"market_open":false}`, "/missing": `{"tokens":[]}`}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/open/stocks" && r.URL.Path != "/closed/stocks" && r.URL.Path != "/missing/stocks" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(bodies[r.URL.Path[:len(r.URL.Path)-len("/stocks")]]))
	}))
	t.Cleanup(srv.Close)
	for prefix, want := range map[string]bool{"/open": true, "/closed": false} {
		open, err := MarketQuoter{BaseURL: srv.URL + prefix, HTTP: srv.Client()}.StockMarketOpen(context.Background())
		if err != nil || open != want {
			t.Fatalf("%s: open %v err %v", prefix, open, err)
		}
	}
	if _, err := (MarketQuoter{BaseURL: srv.URL + "/missing", HTTP: srv.Client()}).StockMarketOpen(context.Background()); err == nil {
		t.Fatal("missing flag must be an error so the gate fails closed")
	}
}
