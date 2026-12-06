package svc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	ToolPropose       = "propose"
	ToolPortfolio     = "portfolio"
	ToolOrders        = "orders"
	ToolCancel        = "cancel"
	ToolPauseAll      = "pause_all"
	ToolLimitsGet     = "limits.get"
	ToolLimitsPropose = "limits.propose"
	ToolModeGet       = "mode.get"
	ToolModePropose   = "mode.propose"
)

type Action struct {
	Type       string `json:"type"`
	Venue      string `json:"venue,omitempty"`
	AssetIn    string `json:"asset_in"`
	AssetOut   string `json:"asset_out"`
	Amount     string `json:"amount"`
	Decimals   int    `json:"decimals"`
	Price      string `json:"price,omitempty"`
	Stop       string `json:"stop,omitempty"`
	Target     string `json:"target,omitempty"`
	DecisionID int64  `json:"decision_id,omitempty"`
	Source     string `json:"source"`
	PUp        string `json:"p_up,omitempty"`
	Forecast   string `json:"forecast,omitempty"`
	// CauseEventID is the wake event behind an autonomous decision; executor events it causes get depth>0.
	CauseEventID int64 `json:"cause_event_id,omitempty"`
	SkipRisk     bool  `json:"skip_risk,omitempty"`
}

type ProposeResult struct {
	Result     string          `json:"result"`
	OrderID    *int64          `json:"order_id,omitempty"`
	ApprovalID *int64          `json:"approval_id,omitempty"`
	Risk       json.RawMessage `json:"risk"`
}

type Executor struct {
	transport func() mcp.Transport
	mu        sync.Mutex
	session   *mcp.ClientSession
}

func NewExecutor(transport func() mcp.Transport) *Executor {
	return &Executor{transport: transport}
}

func NewExecutorHTTP(endpoint, token string) *Executor {
	client := &http.Client{Transport: bearerTransport{token: token, next: http.DefaultTransport}}
	return NewExecutor(func() mcp.Transport { return &mcp.StreamableClientTransport{Endpoint: endpoint, HTTPClient: client} })
}

type bearerTransport struct {
	token string
	next  http.RoundTripper
}

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return b.next.RoundTrip(r)
}

func (e *Executor) Propose(ctx context.Context, a Action) (ProposeResult, error) {
	raw, err := e.Call(ctx, ToolPropose, a)
	if err != nil {
		return ProposeResult{}, err
	}
	var out ProposeResult
	return out, json.Unmarshal(raw, &out)
}

func (e *Executor) Call(ctx context.Context, tool string, args any) (json.RawMessage, error) {
	session, err := e.connect(ctx)
	if err != nil {
		return nil, err
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if errors.Is(err, mcp.ErrConnectionClosed) {
		e.reset()
	}
	if err != nil {
		return nil, fmt.Errorf("executor %s: %w", tool, err)
	}
	return toolPayload(tool, res)
}

func (e *Executor) connect(ctx context.Context) (*mcp.ClientSession, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.session != nil {
		return e.session, nil
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "herdr-orchestrator", Version: "1"}, nil)
	session, err := client.Connect(ctx, e.transport(), nil)
	if err != nil {
		return nil, fmt.Errorf("executor: connect: %w", err)
	}
	e.session = session
	return session, nil
}

func (e *Executor) reset() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.session = nil
}

func toolPayload(tool string, res *mcp.CallToolResult) (json.RawMessage, error) {
	text := firstText(res)
	if res.IsError {
		return nil, fmt.Errorf("executor %s: %s", tool, text)
	}
	if res.StructuredContent != nil {
		return json.Marshal(res.StructuredContent)
	}
	return json.RawMessage(text), nil
}

func firstText(res *mcp.CallToolResult) string {
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			return t.Text
		}
	}
	return ""
}
