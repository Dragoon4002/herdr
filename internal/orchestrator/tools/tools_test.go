package tools

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/toolconfirmation"

	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

type call struct {
	name string
	args any
}

type fakeExecutor struct{ calls []call }

func (f *fakeExecutor) Call(_ context.Context, name string, args any) (json.RawMessage, error) {
	f.calls = append(f.calls, call{name, args})
	return json.RawMessage(`{"ok":true}`), nil
}

type fakeMarket struct {
	paths []string
	from  time.Time
}

func (f *fakeMarket) Raw(_ context.Context, path string, q url.Values) (json.RawMessage, error) {
	f.paths = append(f.paths, path+"?"+q.Encode())
	return json.RawMessage(`{"px":"0.09"}`), nil
}

func (f *fakeMarket) History(_ context.Context, _, _ string, from, _ time.Time) ([]svc.Candle, error) {
	f.from = from
	return []svc.Candle{{C: "1"}}, nil
}

type fakeForecast struct{ req svc.ForecastRequest }

func (f *fakeForecast) Run(_ context.Context, req svc.ForecastRequest) (svc.ForecastResult, error) {
	f.req = req
	return svc.ForecastResult{PUp: 0.8}, nil
}

func names(ts []tool.Tool) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.Name())
	}
	return out
}

func TestToolsNeverExposeWrites(t *testing.T) {
	ts := Build(Deps{Market: &fakeMarket{}, Forecast: &fakeForecast{}, Executor: &fakeExecutor{}})
	for _, n := range names(ts) {
		if strings.Contains(n, "set") || strings.Contains(n, "approve") || n == "executor_propose" {
			t.Fatalf("forbidden tool exposed: %s", n)
		}
	}
	if !contains(names(ts), "limits_propose") || !contains(names(ts), "mode_propose") {
		t.Fatalf("tools %v", names(ts))
	}
}

func TestLimitsProposeForwardsToMCPProposeTool(t *testing.T) {
	exec := &fakeExecutor{}
	out, err := Invoke(t.Context(), Build(Deps{Executor: exec}), "limits_propose", map[string]any{"changes": map[string]any{"daily_cap": "10"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(exec.calls) != 1 || exec.calls[0].name != svc.ToolLimitsPropose || out["ok"] != true {
		t.Fatalf("calls %+v out %v", exec.calls, out)
	}
}

func TestMarketPriceProxiesQuery(t *testing.T) {
	m := &fakeMarket{}
	if _, err := Invoke(t.Context(), Build(Deps{Market: m}), "market_price", map[string]any{"asset": "HBAR"}); err != nil {
		t.Fatal(err)
	}
	if len(m.paths) != 1 || m.paths[0] != "/price?asset=HBAR" {
		t.Fatalf("paths %v", m.paths)
	}
}

func TestForecastRunFetchesCandles(t *testing.T) {
	f := &fakeForecast{}
	out, err := Invoke(t.Context(), Build(Deps{Market: &fakeMarket{}, Forecast: f}), "forecast_run", map[string]any{"asset": "HBAR"})
	if err != nil || out["p_up"] != 0.8 || len(f.req.Candles) != 1 || f.req.TF != DEFAULT_TF {
		t.Fatalf("out %v req %+v err %v", out, f.req, err)
	}
}

func TestForecastRunLookbackScalesWithTimeframe(t *testing.T) {
	m := &fakeMarket{}
	if _, err := Invoke(t.Context(), Build(Deps{Market: m, Forecast: &fakeForecast{}}), "forecast_run", map[string]any{"asset": "hNVDA", "tf": "1d"}); err != nil {
		t.Fatal(err)
	}
	if bars := time.Since(m.from) / (24 * time.Hour); bars < FORECAST_CONTEXT_BARS {
		t.Fatalf("1d lookback covers %d bars, want %d", bars, FORECAST_CONTEXT_BARS)
	}
}

type toolCtx struct{ agent.StrictContextMock }

func (toolCtx) ToolConfirmation() *toolconfirmation.ToolConfirmation { return nil }

func Invoke(ctx context.Context, ts []tool.Tool, name string, args map[string]any) (map[string]any, error) {
	for _, t := range ts {
		if t.Name() != name {
			continue
		}
		runner := t.(interface {
			Run(agent.ToolContext, any) (map[string]any, error)
		})
		return runner.Run(&toolCtx{agent.StrictContextMock{Ctx: ctx}}, args)
	}
	return nil, errors.New("no tool " + name)
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
