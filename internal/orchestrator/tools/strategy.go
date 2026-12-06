package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"google.golang.org/adk/tool"
)

type createStrategyArgs struct {
	Name string          `json:"name"`
	Spec json.RawMessage `json:"spec" jsonschema:"strategy spec JSON (from strategy_compile)"`
}

type backtestArgs struct {
	Spec json.RawMessage `json:"spec"`
	From string          `json:"from" jsonschema:"RFC3339"`
	To   string          `json:"to" jsonschema:"RFC3339"`
}

type idArgs struct {
	ID int64 `json:"id"`
}

type monitorArgs struct {
	Condition json.RawMessage `json:"condition"`
	Action    json.RawMessage `json:"action"`
	Cooldown  string          `json:"cooldown,omitempty" jsonschema:"e.g. 1h"`
}

type eventsArgs struct {
	Type    string `json:"type,omitempty"`
	SinceID int64  `json:"since_id,omitempty"`
	Limit   int    `json:"limit,omitempty"`
}

func strategyTools(s StrategyAPI) []tool.Tool {
	return []tool.Tool{
		New("strategy_create", "Create a strategy (starts in paper).", func(ctx context.Context, a createStrategyArgs) (any, error) {
			return decode(s.Post(ctx, "/strategies", map[string]any{"name": a.Name, "kind": "spec", "spec": a.Spec}))
		}),
		New("strategy_backtest", "Start a backtest; returns an id to poll with strategy_backtest_get.", func(ctx context.Context, a backtestArgs) (any, error) {
			return decode(s.Post(ctx, "/backtest", map[string]any{"strategy": map[string]any{"kind": "spec", "spec": a.Spec}, "from": a.From, "to": a.To}))
		}),
		New("strategy_backtest_get", "Backtest status and report.", func(ctx context.Context, a idArgs) (any, error) {
			return decode(s.Get(ctx, fmt.Sprintf("/backtest/%d", a.ID), nil))
		}),
		New("strategy_list", "List strategies with paper stats.", func(ctx context.Context, _ struct{}) (any, error) {
			return decode(s.Get(ctx, "/strategies", nil))
		}),
		New("strategy_stop", "Stop a strategy.", func(ctx context.Context, a idArgs) (any, error) {
			return map[string]any{"stopped": a.ID}, s.Delete(ctx, fmt.Sprintf("/strategies/%d", a.ID))
		}),
		New("monitor_create", "Create a persistent monitor (condition + action + cooldown).", func(ctx context.Context, a monitorArgs) (any, error) {
			return decode(s.Post(ctx, "/monitors", a))
		}),
		New("monitor_list", "List monitors.", func(ctx context.Context, _ struct{}) (any, error) {
			return decode(s.Get(ctx, "/monitors", nil))
		}),
		New("monitor_delete", "Delete a monitor.", func(ctx context.Context, a idArgs) (any, error) {
			return map[string]any{"deleted": a.ID}, s.Delete(ctx, fmt.Sprintf("/monitors/%d", a.ID))
		}),
		New("events_query", "Query the event log, e.g. what happened overnight.", func(ctx context.Context, a eventsArgs) (any, error) {
			return decode(s.Get(ctx, "/events", values("type", a.Type, "since_id", itoa(a.SinceID), "limit", itoa(int64(a.Limit)))))
		}),
	}
}

func itoa(v int64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatInt(v, 10)
}
