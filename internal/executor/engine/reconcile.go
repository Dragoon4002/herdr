package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/hedera"
)

// Mirror nodes lag consensus by seconds; a tx still missing after this never landed.
const RECONCILE_GRACE = 10 * time.Minute

func (l *Live) Reconcile(ctx context.Context) error {
	if err := l.ResumeSettles(ctx); err != nil {
		slog.Warn("engine: resume sodax settles", "err", err)
	}
	rows, err := l.DB.Query(ctx, `SELECT id, EXTRACT(EPOCH FROM now() - created_at)::bigint
		FROM exec.orders WHERE status = $1 AND mode = 'live' AND venue = $2`, ledger.StatusUnknown, trade.VenueSaucerSwap)
	if err != nil {
		return fmt.Errorf("engine: reconcile: %w", err)
	}
	pending, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ ID, AgeSec int64 }])
	if err != nil {
		return fmt.Errorf("engine: reconcile: %w", err)
	}
	for _, p := range pending {
		if err := l.reconcileOne(ctx, p.ID, time.Duration(p.AgeSec)*time.Second); err != nil {
			slog.Warn("engine: reconcile order", "order", p.ID, "err", err)
		}
	}
	return nil
}

func (l *Live) reconcileOne(ctx context.Context, id int64, age time.Duration) error {
	order, err := ledger.GetOrder(ctx, l.DB, id)
	if err != nil {
		return err
	}
	result, err := l.chainResult(ctx, order)
	switch {
	case errors.Is(err, hedera.ErrNotFound) && age < RECONCILE_GRACE:
		return nil
	case err != nil && !errors.Is(err, hedera.ErrNotFound):
		return err
	case result == hedera.RESULT_SUCCESS:
		return l.landed(ctx, order)
	}
	return pgx.BeginFunc(ctx, l.DB, func(tx pgx.Tx) error {
		return ledger.Fail(ctx, tx, order, "reconciled: tx did not succeed on chain", policy.SourceLineage(order.Source))
	})
}

func (l *Live) chainResult(ctx context.Context, order ledger.Order) (string, error) {
	if order.VenueRef == nil || *order.VenueRef == "" {
		return "", hedera.ErrNotFound
	}
	return l.Mirror.ContractResult(ctx, *order.VenueRef)
}

// ponytail: a landed swap is marked filled without a fill row; live holdings come from the mirror, only avg cost is lost.
func (l *Live) landed(ctx context.Context, order ledger.Order) error {
	return ledger.MarkReconciled(ctx, l.DB, order.ID, ledger.StatusFilled)
}
