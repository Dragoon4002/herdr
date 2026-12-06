package upstream

import (
	"context"
	"net/url"
)

type Action struct {
	Type         string `json:"type"`
	Venue        string `json:"venue"`
	AssetIn      string `json:"asset_in"`
	AssetOut     string `json:"asset_out"`
	Amount       string `json:"amount"`
	Decimals     uint8  `json:"decimals"`
	Price        string `json:"price,omitempty"`
	Stop         string `json:"stop,omitempty"`
	Target       string `json:"target,omitempty"`
	Source       string `json:"source"`
	CauseEventID int64  `json:"cause_event_id,omitempty"`
	Mode         string `json:"mode,omitempty"`
}

type ProposeResult struct {
	Result     string `json:"result"`
	OrderID    *int64 `json:"order_id,omitempty"`
	ApprovalID *int64 `json:"approval_id,omitempty"`
}

type Position struct {
	Asset    string `json:"asset"`
	Qty      string `json:"qty"`
	Decimals uint8  `json:"decimals"`
}

type Portfolio struct {
	Mode      string     `json:"mode"`
	Equity    Decimal    `json:"equity"`
	Positions []Position `json:"positions"`
}

type Executor struct{ client }

func NewExecutor(base string) Executor { return Executor{newClient(base)} }

func (e Executor) Propose(ctx context.Context, a Action) (ProposeResult, error) {
	var res ProposeResult
	return res, e.do(ctx, "POST", "/propose", a, &res)
}

func (e Executor) Portfolio(ctx context.Context, mode string) (Portfolio, error) {
	var pf Portfolio
	return pf, e.do(ctx, "GET", "/portfolio?"+url.Values{"mode": {mode}}.Encode(), nil, &pf)
}
