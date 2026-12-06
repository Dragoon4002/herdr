package policy

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/money"
)

const (
	StateHCSTopic = "hcs_topic"
	statePeak     = "peak_equity."
)

func GetState(ctx context.Context, q DBTX, name string) (string, bool, error) {
	var value string
	err := q.QueryRow(ctx, `SELECT value FROM exec.limits WHERE key = $1`, STATE_PREFIX+name).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("policy: state %s: %w", name, err)
	}
	return value, true, nil
}

func SetState(ctx context.Context, q DBTX, name, value string) error {
	return upsertValue(ctx, q, STATE_PREFIX+name, value)
}

func Paused(ctx context.Context, q DBTX) (bool, error) {
	var paused bool
	if err := q.QueryRow(ctx, `SELECT paused FROM exec.mode`).Scan(&paused); err != nil {
		return false, fmt.Errorf("policy: paused: %w", err)
	}
	return paused, nil
}

// Order creation holds this row lock, so a pause either lands first or waits for the order to commit.
func LockState(ctx context.Context, tx pgx.Tx) (trade.Mode, bool, error) {
	var mode trade.Mode
	var paused bool
	if err := tx.QueryRow(ctx, `SELECT current, paused FROM exec.mode FOR UPDATE`).Scan(&mode, &paused); err != nil {
		return "", false, fmt.Errorf("policy: lock state: %w", err)
	}
	return mode, paused, nil
}

func SetPaused(ctx context.Context, db TxStarter, paused bool, by string) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return SetPausedTx(ctx, tx, paused, by) })
}

func SetPausedTx(ctx context.Context, tx pgx.Tx, paused bool, by string) error {
	if _, err := tx.Exec(ctx, `UPDATE exec.mode SET paused = $1`, paused); err != nil {
		return fmt.Errorf("policy: set paused: %w", err)
	}
	_, err := events.Publish(ctx, tx, events.Draft{Source: SOURCE, Type: events.LimitsChanged,
		Payload: map[string]any{"paused": paused, "by": by}})
	return err
}

// Returns the running peak so the drawdown check compares against the best equity ever seen.
func RecordEquity(ctx context.Context, q DBTX, mode trade.Mode, equity money.Amount) (money.Amount, error) {
	var peak string
	err := q.QueryRow(ctx, `INSERT INTO exec.limits (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET updated_at = now(),
			value = CASE WHEN EXCLUDED.value::numeric > exec.limits.value::numeric THEN EXCLUDED.value ELSE exec.limits.value END
		RETURNING value`, STATE_PREFIX+statePeak+string(mode), equity.String()).Scan(&peak)
	if err != nil {
		return money.Amount{}, fmt.Errorf("policy: peak equity: %w", err)
	}
	return money.Parse(peak, trade.USD_DECIMALS)
}
