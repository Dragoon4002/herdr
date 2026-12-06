package engine

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/approvals"
	"github.com/snehendu098/herdr/internal/executor/audit"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/limitorders"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/money"
)

const (
	ResultExecuted        = "executed"
	ResultPendingApproval = "pending_approval"
	ResultDenied          = "denied"
	AUDIT_TIMEOUT         = 30 * time.Second
)

var (
	ErrLiveUnavailable   = errors.New("engine: live trading unavailable (wallet locked or not set up)")
	ErrDuplicateDecision = errors.New("engine: decision already has an order or pending approval")
)

type LiveExecutor interface {
	Ready(ctx context.Context) error
	Balances(ctx context.Context) (map[string]money.Amount, error)
	Execute(ctx context.Context, order ledger.Order, slippageBps int64, pxOut string) error
}

type Config struct {
	PriceVenues  []string
	OracleVenues []string
	// h-token pairs only trade through the fund vault, whatever venue the proposer named.
	FundAssets []string
}

func (c Config) isFundPair(a trade.Action) bool {
	return slices.Contains(c.FundAssets, a.AssetIn) && slices.Contains(c.FundAssets, a.AssetOut)
}

type Engine struct {
	DB     *pgxpool.Pool
	Prices PriceSource
	Quotes Quoter
	Live   LiveExecutor
	Audit  *audit.Log
	Cfg    Config
	Now    func() time.Time
	// Read per proposal so a key saved in settings applies without restart; nil means always set.
	SODAXKey func(context.Context) (string, error)
	// Nil or failing means unknown, and unknown counts as closed.
	StockMarketOpen func(context.Context) (bool, error)
	// Proposals are serialised so two concurrent trades cannot both pass the daily cap or balance check.
	mu sync.Mutex
}

type ProposeResult struct {
	Result     string          `json:"result"`
	OrderID    *int64          `json:"order_id,omitempty"`
	ApprovalID *int64          `json:"approval_id,omitempty"`
	Risk       riskgate.Result `json:"risk"`
	Mode       trade.Mode      `json:"mode,omitempty"`
}

func (e *Engine) Propose(ctx context.Context, a trade.Action) (ProposeResult, error) {
	if e.Cfg.isFundPair(a) {
		a.Venue = trade.VenueHerdr
	}
	if err := a.Validate(); err != nil {
		return ProposeResult{}, err
	}
	switch a.Type {
	case trade.LimitCancel:
		return e.cancel(ctx, *a.OrderID)
	case trade.LimitMove:
		return e.move(ctx, a)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.decide(ctx, a, false)
}

// Re-runs the full gate at execution time: prices and limits may have moved since the request.
func (e *Engine) DecideApproval(ctx context.Context, id int64, approve bool) (approvals.Approval, *ProposeResult, error) {
	approval, err := approvals.Decide(ctx, e.DB, id, approve, e.Now())
	if err != nil || approval.Status != approvals.StatusApproved {
		return approval, nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	result, err := e.decide(ctx, approval.BoundAction(), true)
	if err != nil && result.OrderID == nil {
		err = joinErr(err, approvals.Reopen(context.WithoutCancel(ctx), e.DB, approval.ID))
	}
	return approval, &result, err
}

func (e *Engine) decide(ctx context.Context, a trade.Action, approved bool) (ProposeResult, error) {
	a, err := e.prepare(ctx, a, approved)
	if err != nil {
		return ProposeResult{}, err
	}
	snap, err := e.snapshot(ctx, a, approved)
	lin, linErr := policy.LineageOf(ctx, e.DB, a)
	if err = errors.Join(err, linErr); err != nil {
		return ProposeResult{}, err
	}
	risk := riskgate.Evaluate(snap.input)
	if a.SkipRisk {
		risk = riskgate.Result{Passed: true, Reason: "risk gate skipped by the manager", Checks: risk.Checks, NotionalUSD: risk.NotionalUSD}
	}
	defer e.auditAsync(a, snap.mode, risk)
	res, err := e.route(ctx, a, snap, risk, lin)
	res.Mode = snap.mode
	return res, err
}

func (e *Engine) route(ctx context.Context, a trade.Action, snap snapshot, risk riskgate.Result, lin policy.Lineage) (ProposeResult, error) {
	switch {
	case !risk.Passed:
		return e.deny(ctx, a, snap, risk, lin)
	case risk.NeedsApproval:
		return e.requestApproval(ctx, a, snap, risk, lin)
	}
	return e.execute(ctx, a, snap, risk, lin)
}

func (e *Engine) prepare(ctx context.Context, a trade.Action, approved bool) (trade.Action, error) {
	if err := e.checkDuplicate(ctx, a, approved); err != nil {
		return a, err
	}
	reg, err := tokens.Load(ctx, e.DB)
	if err != nil {
		return a, err
	}
	a.Type = reg.StockType(a)
	return a, nil
}

// The approved re-run skips approvals: its own row is the one being executed.
func (e *Engine) checkDuplicate(ctx context.Context, a trade.Action, approved bool) error {
	if a.DecisionID == nil {
		return nil
	}
	var dup bool
	err := e.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM exec.orders
			WHERE decision_id = $1 AND status NOT IN ('denied', 'moved', 'failed'))
		OR (NOT $2 AND EXISTS (SELECT 1 FROM exec.approvals WHERE decision_id = $1 AND status = 'pending'))`,
		*a.DecisionID, approved).Scan(&dup)
	if err == nil && dup {
		return ErrDuplicateDecision
	}
	return err
}

func (e *Engine) deny(ctx context.Context, a trade.Action, snap snapshot, risk riskgate.Result, lin policy.Lineage) (ProposeResult, error) {
	var order ledger.Order
	err := pgx.BeginFunc(ctx, e.DB, func(tx pgx.Tx) error {
		var err error
		if order, err = ledger.CreateOrder(ctx, tx, a, snap.mode, ledger.StatusDenied); err != nil {
			return err
		}
		if risk.FailedCheck != riskgate.DrawdownKill {
			return nil
		}
		return e.killSwitch(ctx, tx, snap, risk, lin)
	})
	return ProposeResult{Result: ResultDenied, OrderID: &order.ID, Risk: risk}, err
}

func (e *Engine) killSwitch(ctx context.Context, tx pgx.Tx, snap snapshot, risk riskgate.Result, lin policy.Lineage) error {
	if err := policy.SetPausedTx(ctx, tx, true, "risk_gate"); err != nil {
		return err
	}
	draft := events.Draft{Source: policy.SOURCE, Type: events.RiskBreach, Severity: events.Critical, Payload: map[string]any{
		"check": risk.FailedCheck, "reason": risk.Reason, "mode": snap.mode, "action": "paused"}}
	_, err := events.Publish(ctx, tx, lin.Apply(draft))
	return err
}

func (e *Engine) requestApproval(ctx context.Context, a trade.Action, snap snapshot, risk riskgate.Result, lin policy.Lineage) (ProposeResult, error) {
	var approval approvals.Approval
	err := pgx.BeginFunc(ctx, e.DB, func(tx pgx.Tx) error {
		var err error
		approval, err = approvals.Create(ctx, tx, a, snap.mode, e.Now().Add(snap.limits.ApprovalTTL), lin)
		return err
	})
	return ProposeResult{Result: ResultPendingApproval, ApprovalID: &approval.ID, Risk: risk}, err
}

func (e *Engine) cancel(ctx context.Context, orderID int64) (ProposeResult, error) {
	order, err := limitorders.Cancel(ctx, e.DB, orderID)
	if err != nil {
		return ProposeResult{}, err
	}
	return ProposeResult{Result: ResultExecuted, OrderID: &order.ID, Risk: riskgate.Result{Passed: true}}, nil
}

func (e *Engine) move(ctx context.Context, a trade.Action) (ProposeResult, error) {
	lim, err := policy.LoadLimits(ctx, e.DB)
	if err != nil {
		return ProposeResult{}, err
	}
	res, err := limitorders.Move(ctx, e.DB, *a.OrderID, a.Price, lim)
	if err != nil {
		return ProposeResult{}, err
	}
	if res.Cancelled {
		return ProposeResult{Result: ResultDenied, OrderID: &res.Order.ID,
			Risk: riskgate.Result{FailedCheck: "chase_limit", Reason: res.Reason}}, nil
	}
	return ProposeResult{Result: ResultExecuted, OrderID: &res.Order.ID, Risk: riskgate.Result{Passed: true}}, nil
}

// HCS writes cost HBAR and need an unlocked wallet; a failure never blocks trading.
func (e *Engine) auditAsync(a trade.Action, mode trade.Mode, risk riskgate.Result) {
	if e.Audit == nil {
		return
	}
	rec := audit.Record{TS: e.Now().UTC(), Mode: mode, DecisionID: a.DecisionID, Trigger: a.Source,
		InputsHash: audit.HashInputs(a), RiskResult: risk, Action: a}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), AUDIT_TIMEOUT)
		defer cancel()
		if _, err := e.Audit.Write(ctx, rec); err != nil {
			slog.Debug("engine: audit skipped", "err", err)
		}
	}()
}
