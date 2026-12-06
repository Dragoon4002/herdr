package sodax

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/money"
	sodaxapi "github.com/snehendu098/herdr/internal/sodax"
)

// Mirror nodes trail consensus, so a solved payout may take a few polls to appear.
const RECEIPT_POLLS = 5

var ErrSettleTimeout = errors.New("sodax venue: settlement timed out")

// Settle re-sends the relay (idempotent), polls to a verdict, and books only what the chain shows.
func (v *Venue) Settle(ctx context.Context, p Pending) error {
	if _, err := v.API.SubmitTx(ctx, v.submitRequest(p)); err != nil {
		slog.Warn("sodax venue: relay resubmit", "tx", p.SrcTxHash, "err", err)
	}
	status, err := v.poll(ctx, p)
	switch {
	case err == nil && status.Status == sodaxapi.StatusSolved:
		return v.solved(ctx, p, status)
	case err == nil:
		return v.failed(ctx, p, StateFailed, failureText(status), status.IntentCancelled)
	case errors.Is(err, ErrSettleTimeout):
		return v.failed(ctx, p, StateTimeout, err.Error(), false)
	}
	return err
}

// One status read always happens after the deadline, so a late solve is never cancelled.
func (v *Venue) poll(ctx context.Context, p Pending) (sodaxapi.TxStatus, error) {
	deadline := time.Now().Add(v.settleTimeout())
	for {
		status, err := v.API.TxStatus(ctx, p.SrcTxHash)
		if err == nil && status.Terminal() {
			return status, nil
		}
		if err != nil {
			slog.Warn("sodax venue: status poll", "tx", p.SrcTxHash, "err", err)
		}
		if time.Now().After(deadline) {
			return sodaxapi.TxStatus{}, ErrSettleTimeout
		}
		_ = v.setState(ctx, p.IntentRow, StateSubmitted, nil)
		if err := v.sleep(ctx); err != nil {
			return sodaxapi.TxStatus{}, err
		}
	}
}

func (v *Venue) sleep(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(v.pollEvery()):
		return nil
	}
}

func (v *Venue) solved(ctx context.Context, p Pending, status sodaxapi.TxStatus) error {
	if err := v.setState(ctx, p.IntentRow, StateSolved, intentHash(status.Result)); err != nil {
		return err
	}
	got, err := v.awaitReceived(ctx, p)
	if err != nil || got.Sign() == 0 {
		slog.Warn("sodax venue: solved but no payout seen yet", "order", p.Order.ID, "err", err)
		return ledger.MarkUnknown(ctx, v.DB, p.Order.ID, p.SrcTxHash)
	}
	return v.fill(ctx, p, got)
}

func (v *Venue) awaitReceived(ctx context.Context, p Pending) (*big.Int, error) {
	for range RECEIPT_POLLS {
		got, err := v.Chain.Received(ctx, v.Tokens[p.Order.AssetOut], p.Since)
		if err != nil || got.Sign() > 0 {
			return got, err
		}
		if err := v.sleep(ctx); err != nil {
			return nil, err
		}
	}
	return new(big.Int), nil
}

func (v *Venue) fill(ctx context.Context, p Pending, got *big.Int) error {
	fill := ledger.Fill{QtyOut: money.FromUnits(got, v.Tokens[p.Order.AssetOut].Decimals), Price: p.PriceOut, TxID: p.SrcTxHash}
	return pgx.BeginFunc(ctx, v.DB, func(tx pgx.Tx) error {
		return ledger.ApplyFill(ctx, tx, p.Order, fill, policy.SourceLineage(p.Order.Source))
	})
}

// A failed intent may still have paid out partially; anything received is booked instead of failing.
func (v *Venue) failed(ctx context.Context, p Pending, state, reason string, alreadyCancelled bool) error {
	_ = v.setState(ctx, p.IntentRow, state, nil)
	if got, err := v.Chain.Received(ctx, v.Tokens[p.Order.AssetOut], p.Since); err == nil && got.Sign() > 0 {
		return v.fill(ctx, p, got)
	}
	cancelled := alreadyCancelled
	if !cancelled {
		err := v.cancel(ctx, p)
		cancelled = err == nil
		if err != nil {
			reason = fmt.Sprintf("%s; cancel failed: %v", reason, err)
		}
	}
	return pgx.BeginFunc(ctx, v.DB, func(tx pgx.Tx) error {
		lin := policy.SourceLineage(p.Order.Source)
		if cancelled {
			return ledger.Fail(ctx, tx, p.Order, reason, lin)
		}
		return ledger.FailUnconfirmed(ctx, tx, p.Order, reason, lin)
	})
}

func (v *Venue) cancel(ctx context.Context, p Pending) error {
	intent := p.Intent
	if len(intent) == 0 {
		fetched, err := v.API.IntentByTx(ctx, p.SrcTxHash)
		if err != nil {
			return err
		}
		intent = fetched
	}
	tx, err := v.API.CancelIntentTx(ctx, intent)
	if err != nil {
		return err
	}
	_, err = v.broadcast(ctx, tx, cancelTx())
	return err
}

func failureText(s sodaxapi.TxStatus) string {
	for _, text := range []string{s.UserMessage, s.FailureReason, s.FailedAtStep} {
		if text != "" {
			return text
		}
	}
	return "sodax intent failed"
}

func intentHash(result json.RawMessage) *string {
	var fields struct {
		IntentHash string `json:"intent_hash"`
	}
	if json.Unmarshal(result, &fields) != nil || fields.IntentHash == "" {
		return nil
	}
	return &fields.IntentHash
}

func (v *Venue) pollEvery() time.Duration {
	if v.PollEvery > 0 {
		return v.PollEvery
	}
	return DEFAULT_POLL
}

func (v *Venue) settleTimeout() time.Duration {
	if v.SettleTimeout > 0 {
		return v.SettleTimeout
	}
	return DEFAULT_SETTLE_TIMEOUT
}
