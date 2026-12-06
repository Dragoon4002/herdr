package upstream

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func serve(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestMarketDataSymbols(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sodax/tokens" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"tokens":[{"symbol":"HBAR","kind":"native"},{"symbol":"NVDA","kind":"stock"}]}`))
	})
	md := NewMarketData(url)
	got, err := md.Symbols(context.Background())
	if err != nil || !slices.Equal(got, []string{"HBAR", "NVDA"}) {
		t.Fatalf("got %v err %v", got, err)
	}
	kinds, err := md.Kinds(context.Background())
	if err != nil || kinds["NVDA"] != "stock" || kinds["HBAR"] != "native" {
		t.Fatalf("kinds %v err %v", kinds, err)
	}
}

func TestMarketDataHistoryParsesDecimalStrings(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("asset") != "HBAR" || q.Get("tf") != "1h" || q.Get("from") != "2026-01-01T00:00:00Z" {
			http.Error(w, `{"error":{"code":"bad","message":"bad query"}}`, http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"asset":"HBAR","tf":"1h","candles":[{"ts":"2026-01-01T00:00:00Z","o":"0.1","h":"0.12","l":"0.09","c":"0.11","v":"1000"}]}`))
	})
	got, err := NewMarketData(url).History(context.Background(), "HBAR", "1h", from, from.Add(time.Hour))
	if err != nil || len(got) != 1 || got[0].High != 0.12 || got[0].Volume != 1000 || !got[0].TS.Equal(from) {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestErrorBodySurfaces(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":{"code":"down","message":"upstream down"}}`))
	})
	_, err := NewMarketData(url).Symbols(context.Background())
	if err == nil || err.Error() != "upstream: GET /sodax/tokens: 503 down: upstream down" {
		t.Fatalf("err %v", err)
	}
}

func TestExecutorProposeAndPortfolio(t *testing.T) {
	var got Action
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/propose":
			_ = json.NewDecoder(r.Body).Decode(&got)
			_, _ = w.Write([]byte(`{"result":"executed","order_id":7,"risk":{"passed":true}}`))
		case "/portfolio":
			_, _ = w.Write([]byte(`{"mode":"paper","equity":"1234.5","positions":[{"asset":"HBAR","qty":"500000000","decimals":8}]}`))
		}
	})
	exec := NewExecutor(url)
	res, err := exec.Propose(context.Background(), Action{Type: "swap", AssetIn: "USDC", AssetOut: "HBAR", Amount: "5000000", Decimals: 6, Source: "rule:1"})
	if err != nil || res.Result != "executed" || got.Source != "rule:1" || got.Amount != "5000000" {
		t.Fatalf("res %+v got %+v err %v", res, got, err)
	}
	pf, err := exec.Portfolio(context.Background(), "paper")
	if err != nil || pf.Equity != 1234.5 || pf.Positions[0].Qty != "500000000" {
		t.Fatalf("portfolio %+v err %v", pf, err)
	}
}
