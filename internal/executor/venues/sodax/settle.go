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
	sodaxapi "github.com/snehendu098/herdr/internal/sodax"
)

var ErrSettleTimeout = errors.New("sodax venue: settlement timed out")

// Settle polls until solved, failed or timeout; a failed or timed-out intent is cancelled to recover funds.
func (v *Venue) Settle(ctx context.Context, p Pending) error {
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

func (v *Venue) poll(ctx context.Context, p Pending) (sodaxapi.TxStatus, error) {
	deadline := time.Now().Add(v.settleTimeout())
	for time.Now().Before(deadline) {
		status, err := v.API.TxStatus(ctx, p.SrcTxHash)
		if err == nil && status.Terminal() {
			return status, nil
		}
		if err != nil {
			slog.Warn("sodax venue: status poll", "tx", p.SrcTxHash, "err", err)
		}
		_ = v.setState(ctx, p.IntentRow, StateSubmitted, nil)
		select {
		case <-ctx.Done():
			return sodaxapi.TxStatus{}, ctx.Err()
		case <-time.After(v.pollEvery()):
		}
	}
	return sodaxapi.TxStatus{}, ErrSettleTimeout
}

func (v *Venue) solved(ctx context.Context, p Pending, status sodaxapi.TxStatus) error {
	hash := intentHash(status.Result)
	if err := v.setState(ctx, p.IntentRow, StateSolved, hash); err != nil {
		return err
	}
	// The status API reports no fill amount; the firm quote is the best record until the mirror balance reconciles it.
	fill := ledger.Fill{QtyOut: p.QuotedOut, Price: p.PriceOut, TxID: p.SrcTxHash}
	return pgx.BeginFunc(ctx, v.DB, func(tx pgx.Tx) error {
		return ledger.ApplyFill(ctx, tx, p.Order, fill, policy.SourceLineage(p.Order.Source))
	})
}

func (v *Venue) failed(ctx context.Context, p Pending, state, reason string, alreadyCancelled bool) error {
	_ = v.setState(ctx, p.IntentRow, state, nil)
	if !alreadyCancelled {
		if err := v.cancel(ctx, p); err != nil {
			reason = fmt.Sprintf("%s; cancel failed: %v", reason, err)
		}
	}
	return pgx.BeginFunc(ctx, v.DB, func(tx pgx.Tx) error {
		return ledger.Fail(ctx, tx, p.Order, reason, policy.SourceLineage(p.Order.Source))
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
	_, err = v.broadcast(ctx, tx, expectation{maxValue: new(big.Int)})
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
