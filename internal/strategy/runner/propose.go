package runner

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strconv"

	"github.com/snehendu098/herdr/internal/money"
	"github.com/snehendu098/herdr/internal/strategy/eval"
	"github.com/snehendu098/herdr/internal/strategy/spec"
	"github.com/snehendu098/herdr/internal/strategy/upstream"
)

const (
	QUOTE_ASSET    = "USDC"
	QUOTE_DECIMALS = 6
	PRICE_DECIMALS = 8
	PERCENT        = 100.0

	ACTION_SWAP       = "swap"
	ACTION_STOCK_SWAP = "stock_swap"
	VENUE_SODAX       = "sodax"
	KIND_STOCK        = "stock"

	RESULT_EXECUTED = "executed"
	RESULT_PENDING  = "pending_approval"
	RESULT_DENIED   = "denied"
)

// skipReason explains a signal that is handled without proposing anything.
type skipReason string

const (
	skipNone       skipReason = ""
	skipNoPosition skipReason = "sell without a position"
	skipZeroSize   skipReason = "buy sized to zero"
)

// Returns an error only when the executor could not be asked; denials and skips are final for this signal.
func (r *Runner) propose(ctx context.Context, due dueBar, sig eval.Signal, px float64) error {
	action, skip, err := r.buildAction(ctx, due, sig, px)
	if err != nil {
		return err
	}
	log := slog.With("strategy", due.rec.ID, "asset", due.asset, "signal", sig.Action)
	if skip != skipNone {
		log.Info("runner: proposal skipped", "reason", string(skip))
		return nil
	}
	res, err := r.Executor.Propose(ctx, action)
	if err != nil {
		return fmt.Errorf("propose: %w", err)
	}
	return logResult(log, res)
}

func logResult(log *slog.Logger, res upstream.ProposeResult) error {
	switch res.Result {
	case RESULT_EXECUTED:
		log.Info("runner: proposal executed", "order_id", res.OrderID)
	case RESULT_PENDING:
		log.Info("runner: proposal awaiting human approval", "approval_id", res.ApprovalID)
	case RESULT_DENIED:
		log.Warn("runner: proposal denied by risk gate")
	default:
		return fmt.Errorf("propose: unknown result %q", res.Result)
	}
	return nil
}

func (r *Runner) buildAction(ctx context.Context, due dueBar, sig eval.Signal, px float64) (upstream.Action, skipReason, error) {
	pf, err := r.Executor.Portfolio(ctx, due.rec.Mode)
	if err != nil {
		return upstream.Action{}, skipNone, fmt.Errorf("portfolio: %w", err)
	}
	base, err := r.baseAction(ctx, due, px)
	if err != nil {
		return upstream.Action{}, skipNone, err
	}
	if sig.Action == eval.Sell {
		return sellAction(base, pf, due.asset)
	}
	return buyAction(base, due.rec.Spec.Sizing, sig, px, float64(pf.Equity), due.asset)
}

// Tokenized stocks only trade through SODAX, whatever venue the spec names.
func (r *Runner) baseAction(ctx context.Context, due dueBar, px float64) (upstream.Action, error) {
	kinds, err := r.Tokens.Kinds(ctx)
	if err != nil {
		return upstream.Action{}, fmt.Errorf("token kinds: %w", err)
	}
	a := upstream.Action{Type: ACTION_SWAP, Venue: due.rec.Spec.Venue, Price: formatPrice(px), Source: sourceOf(due.rec.ID), Mode: due.rec.Mode}
	if kinds[due.asset] == KIND_STOCK {
		a.Type, a.Venue = ACTION_STOCK_SWAP, VENUE_SODAX
	}
	return a, nil
}

func buyAction(a upstream.Action, sizing spec.Sizing, sig eval.Signal, px, equity float64, asset string) (upstream.Action, skipReason, error) {
	amount, err := money.Parse(strconv.FormatFloat(quoteNotional(sizing, sig.Stop, equity), 'f', QUOTE_DECIMALS, 64), QUOTE_DECIMALS)
	if err != nil {
		return upstream.Action{}, skipNone, err
	}
	if amount.Units().Sign() <= 0 {
		return upstream.Action{}, skipZeroSize, nil
	}
	a.AssetIn, a.AssetOut, a.Amount, a.Decimals = QUOTE_ASSET, asset, amount.Units().String(), QUOTE_DECIMALS
	if sig.Stop != nil {
		a.Stop = formatPrice(px * (1 - *sig.Stop/PERCENT))
	}
	if sig.Target != nil {
		a.Target = formatPrice(px * (1 + *sig.Target/PERCENT))
	}
	return a, skipNone, nil
}

// risk_pct sizes so that hitting the stop loses value% of equity.
func quoteNotional(sizing spec.Sizing, stopPct *float64, equity float64) float64 {
	if sizing.Type == spec.SizingFixed {
		return sizing.Value
	}
	risked := equity * sizing.Value / PERCENT
	if stopPct == nil {
		return risked
	}
	return math.Min(equity, risked/(*stopPct/PERCENT))
}

func sellAction(a upstream.Action, pf upstream.Portfolio, asset string) (upstream.Action, skipReason, error) {
	for _, pos := range pf.Positions {
		if pos.Asset == asset && pos.Qty != "" && pos.Qty != "0" {
			a.AssetIn, a.AssetOut, a.Amount, a.Decimals = asset, QUOTE_ASSET, pos.Qty, pos.Decimals
			return a, skipNone, nil
		}
	}
	return upstream.Action{}, skipNoPosition, nil
}

func formatPrice(v float64) string {
	return strconv.FormatFloat(math.Round(v*math.Pow10(PRICE_DECIMALS))/math.Pow10(PRICE_DECIMALS), 'f', -1, 64)
}
