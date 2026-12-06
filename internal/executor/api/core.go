package api

import (
	"context"

	"github.com/snehendu098/herdr/internal/executor/approvals"
	"github.com/snehendu098/herdr/internal/executor/audit"
	"github.com/snehendu098/herdr/internal/executor/engine"
	"github.com/snehendu098/herdr/internal/executor/fundlive"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/limitorders"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/executor/wallet"
	"github.com/snehendu098/herdr/internal/settings"
	"github.com/snehendu098/herdr/internal/sodax"
)

// Core holds the operations shared by HTTP and MCP so both surfaces stay payload-identical.
type Core struct {
	Engine    *engine.Engine
	Wallet    *wallet.Wallet
	Live      *engine.Live
	Settings  *settings.Store
	SodaxBase *sodax.Client
	// Nil outside testnet: fund endpoints then answer fund_unavailable.
	Fund *fundlive.Desk
}

type LimitsView struct {
	Limits  policy.Values   `json:"limits"`
	Pending []policy.Change `json:"pending"`
}

// Current mirrors Mode for older clients.
type ModeView struct {
	Mode    trade.Mode         `json:"mode"`
	Current trade.Mode         `json:"current"`
	Paused  bool               `json:"paused"`
	Pending *policy.ModeChange `json:"pending,omitempty"`
}

type OrdersView struct {
	Orders []ledger.Order `json:"orders"`
}

type OrderView struct {
	Order ledger.Order `json:"order"`
}

type RecordsView struct {
	Records []audit.Entry `json:"records"`
}

type GoLiveView struct {
	Current    trade.Mode        `json:"current"`
	Warning    string            `json:"warning"`
	PaperStats engine.PaperStats `json:"paper_stats"`
}

func (c *Core) Limits(ctx context.Context) (LimitsView, error) {
	values, err := policy.Load(ctx, c.Engine.DB)
	if err != nil {
		return LimitsView{}, err
	}
	pending, err := policy.Pending(ctx, c.Engine.DB)
	return LimitsView{Limits: values, Pending: nonNil(pending)}, err
}

func (c *Core) ModeView(ctx context.Context) (ModeView, error) {
	current, err := policy.CurrentMode(ctx, c.Engine.DB)
	if err != nil {
		return ModeView{}, err
	}
	paused, err := policy.Paused(ctx, c.Engine.DB)
	if err != nil {
		return ModeView{}, err
	}
	pending, err := policy.PendingMode(ctx, c.Engine.DB)
	return ModeView{Mode: current, Current: current, Paused: paused, Pending: pending}, err
}

func (c *Core) Orders(ctx context.Context, status string, mode trade.Mode) (OrdersView, error) {
	orders, err := ledger.ListOrders(ctx, c.Engine.DB, status, mode)
	return OrdersView{Orders: nonNil(orders)}, err
}

func (c *Core) Cancel(ctx context.Context, id int64) (OrderView, error) {
	order, err := limitorders.Cancel(ctx, c.Engine.DB, id)
	return OrderView{Order: order}, err
}

func (c *Core) Approvals(ctx context.Context, status string) (map[string][]approvals.Approval, error) {
	list, err := approvals.List(ctx, c.Engine.DB, status)
	return map[string][]approvals.Approval{"approvals": nonNil(list)}, err
}

func (c *Core) GoLive(ctx context.Context, confirmation string) (GoLiveView, error) {
	if err := policy.GoLive(ctx, c.Engine.DB, "user", confirmation); err != nil {
		return GoLiveView{}, err
	}
	stats, err := c.Engine.PaperStats(ctx)
	return GoLiveView{Current: trade.Live, Warning: policy.GO_LIVE_WARNING, PaperStats: stats}, err
}

func (c *Core) Records(ctx context.Context, decisionID *int64) (RecordsView, error) {
	records, err := audit.Records(ctx, c.Engine.DB, decisionID)
	return RecordsView{Records: nonNil(records)}, err
}

func (c *Core) Mode(ctx context.Context, requested trade.Mode) (trade.Mode, error) {
	if requested != "" {
		return requested, nil
	}
	return c.Engine.Mode(ctx)
}

func nonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
