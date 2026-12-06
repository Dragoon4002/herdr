package tools

import (
	"context"
	"encoding/json"

	"google.golang.org/adk/tool"

	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

type modeArgs struct {
	Mode string `json:"mode,omitempty" jsonschema:"paper or live; omit for current"`
}

type ordersArgs struct {
	Status string `json:"status,omitempty"`
	Mode   string `json:"mode,omitempty"`
}

type orderArgs struct {
	OrderID int64 `json:"order_id"`
}

type limitsProposeArgs struct {
	Changes map[string]string `json:"changes" jsonschema:"limit key to new value; tightening applies, loosening waits for the user"`
	Reason  string            `json:"reason,omitempty"`
}

type modeProposeArgs struct {
	Mode   string `json:"mode" jsonschema:"paper or live; live always needs the user to confirm in the dashboard"`
	Reason string `json:"reason,omitempty"`
}

func executorTools(e ExecutorAPI) []tool.Tool {
	call := func(ctx context.Context, name string, args any) (any, error) { return decode(e.Call(ctx, name, args)) }
	return []tool.Tool{
		New("executor_portfolio", "Cash, positions and equity.", func(ctx context.Context, a modeArgs) (any, error) {
			return call(ctx, svc.ToolPortfolio, a)
		}),
		New("executor_orders", "Orders, optionally filtered by status.", func(ctx context.Context, a ordersArgs) (any, error) {
			return call(ctx, svc.ToolOrders, a)
		}),
		New("executor_cancel", "Cancel an open order.", func(ctx context.Context, a orderArgs) (any, error) {
			return call(ctx, svc.ToolCancel, a)
		}),
		New("executor_pause_all", "Kill switch: pause all trading. Always allowed.", func(ctx context.Context, _ struct{}) (any, error) {
			return call(ctx, svc.ToolPauseAll, json.RawMessage(`{}`))
		}),
		New("limits_get", "Current risk limits and pending changes.", func(ctx context.Context, _ struct{}) (any, error) {
			return call(ctx, svc.ToolLimitsGet, json.RawMessage(`{}`))
		}),
		New("limits_propose", "Propose risk-limit changes; the agent can never set limits.", func(ctx context.Context, a limitsProposeArgs) (any, error) {
			return call(ctx, svc.ToolLimitsPropose, map[string]any{"changes": a.Changes, "by": "agent", "reason": a.Reason})
		}),
		New("mode_get", "Current trading mode (paper/live).", func(ctx context.Context, _ struct{}) (any, error) {
			return call(ctx, svc.ToolModeGet, json.RawMessage(`{}`))
		}),
		New("mode_propose", "Propose a mode change; paper to live needs the user.", func(ctx context.Context, a modeProposeArgs) (any, error) {
			return call(ctx, svc.ToolModePropose, map[string]any{"mode": a.Mode, "by": "agent", "reason": a.Reason})
		}),
	}
}
