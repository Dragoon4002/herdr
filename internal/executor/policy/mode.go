package policy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

const (
	GO_LIVE_PHRASE  = "GO LIVE"
	GO_LIVE_WARNING = "Not recommended — run in paper ≥7 days first"
)

var (
	ErrConfirmation = errors.New("policy: confirmation must be exactly \"GO LIVE\"")
	ErrInvalidMode  = errors.New("policy: invalid mode")
)

type ModeChange struct {
	ID        int64      `json:"id"`
	Old       trade.Mode `json:"old"`
	New       trade.Mode `json:"new"`
	By        string     `json:"by"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
}

type ModeResult struct {
	Applied   bool       `json:"applied"`
	Current   trade.Mode `json:"current"`
	PendingID *int64     `json:"pending_id,omitempty"`
}

func CurrentMode(ctx context.Context, q DBTX) (trade.Mode, error) {
	var mode trade.Mode
	if err := q.QueryRow(ctx, `SELECT current FROM exec.mode`).Scan(&mode); err != nil {
		return "", fmt.Errorf("policy: mode: %w", err)
	}
	return mode, nil
}

// Going to paper only reduces risk so it applies at once; going live always waits for the human GO LIVE.
func ProposeMode(ctx context.Context, db TxStarter, mode trade.Mode, by string) (ModeResult, error) {
	if !mode.Valid() {
		return ModeResult{}, ErrInvalidMode
	}
	var result ModeResult
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		current, err := lockedMode(ctx, tx)
		if err != nil || current == mode {
			result = ModeResult{Applied: current == mode, Current: current}
			return err
		}
		if mode == trade.Paper {
			result = ModeResult{Applied: true, Current: mode}
			return applyMode(ctx, tx, current, mode, by)
		}
		id, err := insertModeChange(ctx, tx, current, mode, by, "pending")
		result = ModeResult{Current: current, PendingID: &id}
		return err
	})
	return result, err
}

func GoLive(ctx context.Context, db TxStarter, by, confirmation string) error {
	if confirmation != GO_LIVE_PHRASE {
		return ErrConfirmation
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		current, err := lockedMode(ctx, tx)
		if err != nil || current == trade.Live {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE exec.mode_changes SET status = 'applied' WHERE status = 'pending' AND new = 'live'`); err != nil {
			return fmt.Errorf("policy: settle pending: %w", err)
		}
		return applyMode(ctx, tx, current, trade.Live, by)
	})
}

func PendingMode(ctx context.Context, q DBTX) (*ModeChange, error) {
	rows, err := q.Query(ctx, `SELECT id, old, new, by, status, created_at FROM exec.mode_changes
		WHERE status = 'pending' ORDER BY id DESC LIMIT 1`)
	if err != nil {
		return nil, fmt.Errorf("policy: pending mode: %w", err)
	}
	changes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ModeChange])
	if err != nil || len(changes) == 0 {
		return nil, err
	}
	return &changes[0], nil
}

func lockedMode(ctx context.Context, tx pgx.Tx) (trade.Mode, error) {
	var mode trade.Mode
	if err := tx.QueryRow(ctx, `SELECT current FROM exec.mode FOR UPDATE`).Scan(&mode); err != nil {
		return "", fmt.Errorf("policy: lock mode: %w", err)
	}
	return mode, nil
}

func applyMode(ctx context.Context, tx pgx.Tx, old, new trade.Mode, by string) error {
	if _, err := tx.Exec(ctx, `UPDATE exec.mode SET current = $1, changed_at = now()`, new); err != nil {
		return fmt.Errorf("policy: set mode: %w", err)
	}
	if _, err := insertModeChange(ctx, tx, old, new, by, "applied"); err != nil {
		return err
	}
	_, err := events.Publish(ctx, tx, events.Draft{Source: SOURCE, Type: events.ModeChanged,
		Payload: map[string]any{"old": old, "new": new, "by": by}})
	return err
}

func insertModeChange(ctx context.Context, tx pgx.Tx, old, new trade.Mode, by, status string) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO exec.mode_changes (old, new, by, status) VALUES ($1, $2, $3, $4) RETURNING id`,
		old, new, by, status).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("policy: record mode change: %w", err)
	}
	return id, nil
}
