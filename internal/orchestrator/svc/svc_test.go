package svc

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestFundReadsStringAndNumberValues(t *testing.T) {
	base := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fund" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"vault":"0x1","nav_usd":"10234.55","max_trade_bps":2000,"holdings":[{"symbol":"hBTC","decimals":18,"units":"20000000000000000","amount":"0.02","value_usd":2000.5}]}`)
	})
	f, err := NewExecutorAPI(base).Fund(t.Context())
	if err != nil || f.NavUSD != 10234.55 || f.Value("hBTC") != 2000.5 || f.Value("hETH") != 0 || f.Holdings[0].Amount != "0.02" {
		t.Fatalf("fund %+v %v", f, err)
	}
}

func serve(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	return s.URL
}

func TestMarketHistoryAndNews(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/history":
			if r.URL.Query().Get("asset") != "HBAR" || r.URL.Query().Get("tf") != "1h" {
				t.Errorf("query %v", r.URL.Query())
			}
			_, _ = io.WriteString(w, `{"asset":"HBAR","tf":"1h","candles":[{"ts":"2026-12-01T00:00:00Z","o":"1","h":"2","l":"0.5","c":"1.5","v":"10"}]}`)
		case "/news":
			_, _ = io.WriteString(w, `{"items":[{"id":"n1","title":"HBAR up","ts":"2026-12-01T00:00:00Z"}]}`)
		}
	})
	m := NewMarket(url)
	candles, err := m.History(t.Context(), "HBAR", "1h", time.Time{}, time.Time{})
	if err != nil || len(candles) != 1 || candles[0].C != "1.5" {
		t.Fatalf("candles %+v err %v", candles, err)
	}
	news, err := m.News(t.Context(), "HBAR", time.Time{})
	if err != nil || news[0].ID != "n1" {
		t.Fatalf("news %+v err %v", news, err)
	}
}

func TestServiceErrorIsDecoded(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"error":{"code":"forecast_unavailable","message":"model not loaded"}}`)
	})
	_, err := NewForecast(url, "").Run(t.Context(), ForecastRequest{Asset: "HBAR"})
	var apiErr *APIError
	if !asAPIError(err, &apiErr) || apiErr.Code != "forecast_unavailable" || apiErr.Status != 503 {
		t.Fatalf("err %v", err)
	}
}

func TestForecastRun(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var req ForecastRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Horizon != 24 || len(req.Candles) != 1 {
			t.Errorf("req %+v", req)
		}
		_, _ = io.WriteString(w, `{"p_up":0.74,"last":"0.091","regime":"up","model":"Kronos-small"}`)
	})
	got, err := NewForecast(url, "").Run(t.Context(), ForecastRequest{Asset: "HBAR", TF: "1h", Candles: []Candle{{C: "1"}}, Horizon: 24})
	if err != nil || got.PUp != 0.74 || got.Regime != "up" {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestForecastPrefersFreshLatestWithToken(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("auth %q", r.Header.Get("Authorization"))
		}
		if r.Method != http.MethodGet || r.URL.Path != "/forecast/latest" || r.URL.Query().Get("tf") != "1h" {
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
		_, _ = io.WriteString(w, `{"p_up":0.81,"regime":"up","as_of":"2026-12-06T00:00:00Z","stale":false}`)
	})
	got, err := NewForecast(url, "tok").Run(t.Context(), ForecastRequest{Asset: "HBAR", TF: "1h"})
	if err != nil || got.PUp != 0.81 {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestForecastFallsBackToPostWhenLatestStaleOrMissing(t *testing.T) {
	for _, latest := range []func(http.ResponseWriter){
		func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":{"code":"not_ready"}}`)
		},
		func(w http.ResponseWriter) { _, _ = io.WriteString(w, `{"p_up":0.1,"stale":true}`) },
	} {
		posts := 0
		url := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				latest(w)
				return
			}
			posts++
			_, _ = io.WriteString(w, `{"p_up":0.66}`)
		})
		got, err := NewForecast(url, "").Run(t.Context(), ForecastRequest{Asset: "HBAR", TF: "1h"})
		if err != nil || got.PUp != 0.66 || posts != 1 {
			t.Fatalf("got %+v posts %d err %v", got, posts, err)
		}
	}
}

func TestForecastPushConfig(t *testing.T) {
	var got ForecastConfig
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/config" || r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("unexpected %s %s %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = io.WriteString(w, `{}`)
	})
	cfg := ForecastConfig{Paths: 20, MaxContext: 128, Watchlist: []string{"HBAR"}, TF: "1h"}
	if err := NewForecast(url, "tok").PushConfig(t.Context(), cfg); err != nil || got.Paths != 20 || got.MaxContext != 128 {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestStrategyValidate(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/strategies/validate" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"valid":false,"errors":[{"path":"entry","message":"required"}]}`)
	})
	got, err := NewStrategy(url).Validate(t.Context(), json.RawMessage(`{"assets":["HBAR"]}`))
	if err != nil || got.Valid || got.Errors[0].Path != "entry" {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestExecutorHTTPSendsBearer(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "executor", Version: "test"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "mode.get"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, map[string]any, error) {
		return nil, map[string]any{"mode": "paper"}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	})
	exec := NewExecutorHTTP(url+"/mcp", "tok")
	_, err := exec.Call(t.Context(), ToolModeGet, struct{}{})
	if exec.session != nil {
		t.Cleanup(func() { _ = exec.session.Close() })
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestExecutorProposeOverMCP(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "executor", Version: "test"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "propose"}, func(_ context.Context, _ *mcp.CallToolRequest, in Action) (*mcp.CallToolResult, map[string]any, error) {
		if in.AssetIn != "USDC" {
			t.Errorf("args %+v", in)
		}
		return nil, map[string]any{"result": "pending_approval", "approval_id": 9, "risk": map[string]any{"passed": true}}, nil
	})
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), serverT, nil); err != nil {
		t.Fatal(err)
	}
	exec := NewExecutor(func() mcp.Transport { return clientT })
	got, err := exec.Propose(t.Context(), Action{Type: "swap", AssetIn: "USDC", AssetOut: "HBAR", Amount: "5000000", Decimals: 6})
	if err != nil || got.Result != "pending_approval" || got.ApprovalID == nil || *got.ApprovalID != 9 {
		t.Fatalf("got %+v err %v", got, err)
	}
}
