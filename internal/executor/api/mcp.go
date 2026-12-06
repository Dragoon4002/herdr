package api

import (
	"context"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/snehendu098/herdr/internal/executor/audit"
	"github.com/snehendu098/herdr/internal/executor/engine"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

const (
	MCP_NAME    = "herdr-executor"
	MCP_VERSION = "0.1.0"
	MCP_ACTOR   = MCP_SOURCE
)

type empty struct{}

type modeArg struct {
	Mode trade.Mode `json:"mode,omitempty" jsonschema:"paper or live; defaults to current mode"`
}

type ordersArgs struct {
	Status string     `json:"status,omitempty"`
	Mode   trade.Mode `json:"mode,omitempty"`
}

type orderIDArg struct {
	OrderID int64 `json:"order_id"`
}

type limitsArgs struct {
	Changes map[string]string `json:"changes" jsonschema:"limit key to new value; loosening needs human confirmation"`
}

type modeProposal struct {
	Mode trade.Mode `json:"mode" jsonschema:"paper applies now; live only creates a pending request for the human"`
}

// Agents get propose-only powers: nothing here can loosen limits, go live, approve, or touch the wallet.
func (c *Core) MCPHandler(token string) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: MCP_NAME, Version: MCP_VERSION}, nil)
	c.addTradingTools(server)
	c.addReadTools(server)
	c.addOrderTools(server)
	c.addSettingsTools(server)
	return bearer(token, mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil))
}

func (c *Core) addTradingTools(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "propose", Description: "Submit an action to the risk gate; executes, queues for approval, or denies."},
		func(ctx context.Context, _ *mcp.CallToolRequest, a trade.Action) (*mcp.CallToolResult, engine.ProposeResult, error) {
			a.Source, a.SkipRisk = MCP_SOURCE, false
			res, err := c.Engine.Propose(ctx, a)
			return nil, res, err
		})
}

func (c *Core) addReadTools(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "portfolio", Description: "Cash, positions, PnL and equity for a mode."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in modeArg) (*mcp.CallToolResult, engine.Portfolio, error) {
			mode, err := c.Mode(ctx, in.Mode)
			if err != nil {
				return nil, engine.Portfolio{}, err
			}
			p, err := c.Engine.Portfolio(ctx, mode)
			return nil, p, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "orders", Description: "List orders, optionally by status and mode."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in ordersArgs) (*mcp.CallToolResult, OrdersView, error) {
			v, err := c.Orders(ctx, in.Status, in.Mode)
			return nil, v, err
		})
}

func (c *Core) addOrderTools(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "cancel", Description: "Cancel an open limit order (always allowed)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in orderIDArg) (*mcp.CallToolResult, OrderView, error) {
			v, err := c.Cancel(ctx, in.OrderID)
			return nil, v, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "pause_all", Description: "Kill switch: pause all trading. Only a human can resume."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, map[string]bool, error) {
			return nil, map[string]bool{"paused": true}, c.Engine.Pause(ctx, MCP_ACTOR)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "hcs.log", Description: "Write a decision record to the HCS audit topic."},
		func(ctx context.Context, _ *mcp.CallToolRequest, rec audit.Record) (*mcp.CallToolResult, audit.Entry, error) {
			e, err := c.Engine.LogDecision(ctx, rec)
			return nil, e, err
		})
}

func (c *Core) addSettingsTools(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "limits.get", Description: "Current limits and pending loosening requests."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, LimitsView, error) {
			v, err := c.Limits(ctx)
			return nil, v, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "limits.propose", Description: "Propose limit changes: tightening applies, loosening waits for the human."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in limitsArgs) (*mcp.CallToolResult, policy.Proposal, error) {
			p, err := policy.Propose(ctx, c.Engine.DB, in.Changes, MCP_ACTOR)
			return nil, p, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "mode.get", Description: "Current trading mode and any pending change."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, ModeView, error) {
			v, err := c.ModeView(ctx)
			return nil, v, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "mode.propose", Description: "Propose a mode change; going live always needs the human GO LIVE."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in modeProposal) (*mcp.CallToolResult, policy.ModeResult, error) {
			r, err := policy.ProposeMode(ctx, c.Engine.DB, in.Mode, MCP_ACTOR)
			return nil, r, err
		})
}
