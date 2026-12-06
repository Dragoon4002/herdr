package runner

import (
	"context"
	"fmt"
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
	ACTION_SWAP    = "swap"
	PERCENT        = 100.0
)

func (r *Runner) propose(ctx context.Context, due dueBar, sig eval.Signal, px float64) error {
	action, ok, err := r.buildAction(ctx, due, sig, px)
	if err != nil || !ok {
		return err
	}
	res, err := r.executor.Propose(ctx, action)
	if err != nil {
		return fmt.Errorf("propose: %w", err)
	}
	if res.Result == "denied" {
		return fmt.Errorf("propose: denied by risk gate")
	}
	return nil
}

func (r *Runner) buildAction(ctx context.Context, due dueBar, sig eval.Signal, px float64) (upstream.Action, bool, error) {
	pf, err := r.executor.Portfolio(ctx, due.rec.Mode)
	if err != nil {
		return upstream.Action{}, false, fmt.Errorf("portfolio: %w", err)
	}
	base := upstream.Action{Type: ACTION_SWAP, Venue: due.rec.Spec.Venue, Price: formatPrice(px),
		Source: "rule:" + strconv.FormatInt(due.rec.ID, 10), Mode: due.rec.Mode}
	if sig.Action == eval.Sell {
		return sellAction(base, pf, due.asset)
	}
	return buyAction(base, due.rec.Spec.Sizing, sig, px, float64(pf.Equity), due.asset)
}

func buyAction(a upstream.Action, sizing spec.Sizing, sig eval.Signal, px, equity float64, asset string) (upstream.Action, bool, error) {
	amount, err := money.Parse(strconv.FormatFloat(quoteNotional(sizing, sig.Stop, equity), 'f', QUOTE_DECIMALS, 64), QUOTE_DECIMALS)
	if err != nil || amount.Units().Sign() <= 0 {
		return upstream.Action{}, false, err
	}
	a.AssetIn, a.AssetOut, a.Amount, a.Decimals = QUOTE_ASSET, asset, amount.Units().String(), QUOTE_DECIMALS
	if sig.Stop != nil {
		a.Stop = formatPrice(px * (1 - *sig.Stop/PERCENT))
	}
	if sig.Target != nil {
		a.Target = formatPrice(px * (1 + *sig.Target/PERCENT))
	}
	return a, true, nil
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

func sellAction(a upstream.Action, pf upstream.Portfolio, asset string) (upstream.Action, bool, error) {
	for _, pos := range pf.Positions {
		if pos.Asset == asset && pos.Qty != "" && pos.Qty != "0" {
			a.AssetIn, a.AssetOut, a.Amount, a.Decimals = asset, QUOTE_ASSET, pos.Qty, pos.Decimals
			return a, true, nil
		}
	}
	return upstream.Action{}, false, nil
}

func formatPrice(v float64) string {
	return strconv.FormatFloat(math.Round(v*math.Pow10(PRICE_DECIMALS))/math.Pow10(PRICE_DECIMALS), 'f', -1, 64)
}
