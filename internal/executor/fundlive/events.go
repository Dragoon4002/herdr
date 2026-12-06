package fundlive

import (
	"context"
	"log/slog"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/policy"
)

const (
	FundTrade      = "fund.trade"
	FundSettled    = "fund.settled"
	FundCreated    = "fund.created"
	FundSyncFailed = "fund.price_sync_failed"
	FundInvestor   = "fund.investor_set"
	HCS_TIMEOUT    = 30 * time.Second
)

func draft(typ string, payload map[string]any) events.Draft {
	return events.Draft{Source: policy.SOURCE, Type: typ, Severity: events.Info, Payload: payload}
}

func publish(ctx context.Context, tx pgx.Tx, d events.Draft) error {
	_, err := events.Publish(ctx, tx, d)
	return err
}

func (d *Desk) emit(ctx context.Context, ev events.Draft) error {
	return pgx.BeginFunc(context.WithoutCancel(ctx), d.DB, func(tx pgx.Tx) error {
		return publish(ctx, tx, ev)
	})
}

func (d *Desk) publishSyncFailure(ctx context.Context, symbols []string, cause error) {
	ev := draft(FundSyncFailed, map[string]any{"symbols": symbols, "reason": cause.Error()})
	ev.Severity = events.Warn
	if err := d.emit(ctx, ev); err != nil {
		slog.Warn("fundlive: record sync failure", "err", err)
	}
}

// HCS is the public audit trail, not the ledger: a failed submit is logged and never blocks trading.
func (d *Desk) announce(vault common.Address, msg map[string]any) {
	go func() {
		ctx, cancel := context.WithTimeout(d.Background, HCS_TIMEOUT)
		defer cancel()
		state, err := d.Chain.State(ctx, vault)
		if err != nil || state.DecisionsTopic == "" {
			return
		}
		if err := d.HCS.Publish(ctx, state.DecisionsTopic, msg); err != nil {
			slog.Warn("fundlive: hcs publish", "topic", state.DecisionsTopic, "type", msg["t"], "err", err)
		}
	}()
}
