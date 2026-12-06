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
	StatePaused   = "paused"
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
	value, _, err := GetState(ctx, q, StatePaused)
	return value == "true", err
}

func SetPaused(ctx context.Context, db TxStarter, paused bool, by string) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return SetPausedTx(ctx, tx, paused, by) })
}

func SetPausedTx(ctx context.Context, tx pgx.Tx, paused bool, by string) error {
	if err := SetState(ctx, tx, StatePaused, fmt.Sprint(paused)); err != nil {
		return err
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
