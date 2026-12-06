package engine

import (
	"context"
	"fmt"
	"math/big"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/paper"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/money"
)

const PRICE_DIGITS = 8

func (e *Engine) execute(ctx context.Context, a trade.Action, snap snapshot, risk riskgate.Result, lin policy.Lineage) (ProposeResult, error) {
	if snap.mode == trade.Live && e.Live == nil {
		return ProposeResult{}, ErrLiveUnavailable
	}
	if snap.mode == trade.Live {
		if err := e.Live.Ready(ctx); err != nil {
			return ProposeResult{}, err
		}
	}
	order, halt, err := e.createOrder(ctx, a, snap.mode)
	if err != nil {
		return ProposeResult{}, err
	}
	if halt != "" {
		risk = riskgate.Result{FailedCheck: halt, Reason: "state changed during decision", NotionalUSD: risk.NotionalUSD}
		return ProposeResult{Result: ResultDenied, OrderID: &order.ID, Risk: risk}, nil
	}
	result := ProposeResult{Result: ResultExecuted, OrderID: &order.ID, Risk: risk}
	if a.IsLimit() {
		return result, nil
	}
	pxOut := priceString(snap.prices.get(a.AssetOut).Px)
	if snap.mode == trade.Paper {
		return result, e.fillPaper(ctx, order, snap, pxOut, lin)
	}
	return result, e.executeLive(ctx, order, snap, pxOut)
}

// A pause or mode flip that lands after the snapshot turns the order into a denial.
func (e *Engine) createOrder(ctx context.Context, a trade.Action, mode trade.Mode) (ledger.Order, riskgate.Code, error) {
	var order ledger.Order
	var halt riskgate.Code
	err := pgx.BeginFunc(ctx, e.DB, func(tx pgx.Tx) error {
		var err error
		if halt, err = haltCheck(ctx, tx, mode); err != nil {
			return err
		}
		order, err = ledger.CreateOrder(ctx, tx, a, mode, initialStatus(a, halt))
		return err
	})
	return order, halt, err
}

func haltCheck(ctx context.Context, tx pgx.Tx, mode trade.Mode) (riskgate.Code, error) {
	current, paused, err := policy.LockState(ctx, tx)
	switch {
	case err != nil:
		return "", err
	case paused:
		return riskgate.Paused, nil
	case current != mode:
		return riskgate.ModeMismatch, nil
	}
	return "", nil
}

func initialStatus(a trade.Action, halt riskgate.Code) string {
	switch {
	case halt != "":
		return ledger.StatusDenied
	case a.IsLimit():
		return ledger.StatusOpen
	}
	return ledger.StatusSubmitted
}

// Paper prefers the real mainnet quote (fees + impact included); prices are only the fallback.
func (e *Engine) fillPaper(ctx context.Context, order ledger.Order, snap snapshot, pxOut string, lin policy.Lineage) error {
	qty, err := e.paperQty(ctx, order, snap)
	if err != nil {
		return err
	}
	return paper.FillMarket(ctx, e.DB, order, qty, pxOut, lin)
}

func (e *Engine) paperQty(ctx context.Context, order ledger.Order, snap snapshot) (money.Amount, error) {
	if snap.input.QuoteOut != nil {
		return *snap.input.QuoteOut, nil
	}
	reg, err := tokens.Load(ctx, e.DB)
	if err != nil {
		return money.Amount{}, err
	}
	out, ok := reg[order.AssetOut]
	if !ok {
		return money.Amount{}, fmt.Errorf("engine: unknown token %s", order.AssetOut)
	}
	pxIn, _ := snap.prices.fn(order.AssetIn)
	pxOut, _ := snap.prices.fn(order.AssetOut)
	return paper.SimulateOut(order.Action().AmountIn(), pxIn, pxOut, out.Decimals, paper.FEE_BPS), nil
}

func (e *Engine) executeLive(ctx context.Context, order ledger.Order, snap snapshot, pxOut string) error {
	err := e.Live.Execute(ctx, order, snap.limits.SlippageBps, pxOut)
	if err == nil {
		return nil
	}
	failErr := pgx.BeginFunc(context.WithoutCancel(ctx), e.DB, func(tx pgx.Tx) error {
		current, lockErr := ledger.LockOrder(ctx, tx, order.ID)
		if lockErr != nil || current.Status != ledger.StatusSubmitted {
			return lockErr
		}
		return ledger.Fail(ctx, tx, order, err.Error(), policy.SourceLineage(order.Source))
	})
	return fmt.Errorf("engine: live %s order %d: %w", order.Venue, order.ID, joinErr(err, failErr))
}

func joinErr(primary, secondary error) error {
	if secondary == nil {
		return primary
	}
	return fmt.Errorf("%w (and recording failure: %v)", primary, secondary)
}

func priceString(px *big.Rat) string {
	if px == nil {
		return "0"
	}
	return px.FloatString(PRICE_DIGITS)
}
