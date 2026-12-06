package runner

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/strategy/eval"
)

// isNewAction emits on a change of direction; a hold re-arms, so buy -> hold -> buy signals twice like the backtest.
func (r *Runner) isNewAction(ctx context.Context, key barKey, action string) (bool, error) {
	if action == eval.Hold {
		r.setLastAction(key, eval.Hold)
		return false, nil
	}
	last, err := r.lastActionFor(ctx, key)
	return last != action, err
}

func (r *Runner) setLastAction(key barKey, action string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastAction[key] = action
}

// After a restart the in-memory state is empty; the last published signal stands in so nothing is proposed twice.
func (r *Runner) lastActionFor(ctx context.Context, key barKey) (string, error) {
	r.mu.Lock()
	last, ok := r.lastAction[key]
	r.mu.Unlock()
	if ok {
		return last, nil
	}
	err := r.DB.QueryRow(ctx, `SELECT payload->>'signal' FROM shared.events
		WHERE type = $1 AND payload->>'strategy_id' = $2 AND payload->>'asset' = $3 ORDER BY id DESC LIMIT 1`,
		events.StrategySignal, strconv.FormatInt(key.strategyID, 10), key.asset).Scan(&last)
	if errors.Is(err, pgx.ErrNoRows) {
		last, err = eval.Hold, nil
	}
	if err != nil {
		return "", fmt.Errorf("runner: last signal: %w", err)
	}
	r.setLastAction(key, last)
	return last, nil
}
