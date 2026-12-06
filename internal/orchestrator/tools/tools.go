package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"

	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

const (
	DEFAULT_TF       = "1h"
	FORECAST_HORIZON = 24
	// Kronos-small's context window; the forecast service rejects fewer than 32 bars.
	FORECAST_CONTEXT_BARS = 512
)

var timeframeBars = map[string]time.Duration{"1m": time.Minute, "1h": time.Hour, "1d": 24 * time.Hour}

// A fixed span starves coarse timeframes (21 days is only 21 daily bars), so the span follows the bar size.
func ForecastLookback(tf string) time.Duration {
	bar, ok := timeframeBars[tf]
	if !ok {
		bar = time.Hour
	}
	return FORECAST_CONTEXT_BARS * bar
}

type MarketAPI interface {
	Raw(ctx context.Context, path string, query url.Values) (json.RawMessage, error)
	History(ctx context.Context, asset, tf string, from, to time.Time) ([]svc.Candle, error)
}

type ForecastAPI interface {
	Run(ctx context.Context, req svc.ForecastRequest) (svc.ForecastResult, error)
}

type StrategyAPI interface {
	Get(ctx context.Context, path string, query url.Values) (json.RawMessage, error)
	Post(ctx context.Context, path string, body any) (json.RawMessage, error)
	Delete(ctx context.Context, path string) error
}

type ExecutorAPI interface {
	Call(ctx context.Context, tool string, args any) (json.RawMessage, error)
}

type Deps struct {
	Market   MarketAPI
	Forecast ForecastAPI
	Strategy StrategyAPI
	Executor ExecutorAPI
}

// Build exposes read tools plus propose-only executor tools; limits/mode can never be set from here.
func Build(d Deps) []tool.Tool {
	var out []tool.Tool
	if d.Market != nil {
		out = append(out, marketTools(d.Market)...)
	}
	if d.Market != nil && d.Forecast != nil {
		out = append(out, forecastTool(d.Market, d.Forecast))
	}
	if d.Executor != nil {
		out = append(out, executorTools(d.Executor)...)
	}
	if d.Strategy != nil {
		out = append(out, strategyTools(d.Strategy)...)
	}
	return out
}

// New wraps a handler as an ADK function tool; handler errors go back to the model as data.
func New[A any](name, description string, run func(context.Context, A) (any, error)) tool.Tool {
	t, err := functiontool.New(functiontool.Config{Name: name, Description: description},
		func(ctx agent.ToolContext, args A) (any, error) {
			out, err := run(ctx, args)
			if err != nil {
				return map[string]any{"error": err.Error()}, nil
			}
			return out, nil
		})
	if err != nil {
		panic(fmt.Sprintf("tools: %s: %v", name, err))
	}
	return t
}

func decode(raw json.RawMessage, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	var out any
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	return out, json.Unmarshal(raw, &out)
}

func values(pairs ...string) url.Values {
	q := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			q.Set(pairs[i], pairs[i+1])
		}
	}
	return q
}
