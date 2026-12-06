package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/strategy/backtest"
	"github.com/snehendu098/herdr/internal/strategy/eval"
	"github.com/snehendu098/herdr/internal/strategy/spec"
	"github.com/snehendu098/herdr/internal/strategy/strategies"
	"github.com/snehendu098/herdr/internal/strategy/upstream"
)

const (
	SOURCE          = "strategy"
	WARMUP_BARS     = 300
	RELOAD_INTERVAL = 5 * time.Second
)

type Executor interface {
	Propose(ctx context.Context, a upstream.Action) (upstream.ProposeResult, error)
	Portfolio(ctx context.Context, mode string) (upstream.Portfolio, error)
}

type barKey struct {
	strategyID int64
	asset      string
}

type dueBar struct {
	rec     strategies.Record
	asset   string
	closeTS time.Time
}

// ponytail: evaluations run inline on the tick loop; move to a worker pool if many strategies share a bar close.
type Runner struct {
	db       *pgxpool.Pool
	history  backtest.HistoryFetcher
	python   backtest.PythonRunner
	executor Executor

	mu         sync.Mutex
	active     []strategies.Record
	lastBar    map[barKey]time.Time
	lastAction map[barKey]string
}

func New(pool *pgxpool.Pool, history backtest.HistoryFetcher, python backtest.PythonRunner, executor Executor) *Runner {
	return &Runner{db: pool, history: history, python: python, executor: executor,
		lastBar: map[barKey]time.Time{}, lastAction: map[barKey]string{}}
}

func (r *Runner) Reload(ctx context.Context) error {
	active, err := strategies.Store{DB: r.db}.Active(ctx)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.active = active
	r.mu.Unlock()
	return nil
}

func (r *Runner) HandleTick(ctx context.Context, tick redisx.Tick) error {
	var errs []error
	for _, due := range r.closedBars(tick) {
		if err := r.evaluate(ctx, due); err != nil {
			errs = append(errs, fmt.Errorf("strategy %d %s: %w", due.rec.ID, due.asset, err))
		}
	}
	return errors.Join(errs...)
}

// A tick in a new timeframe bucket means the previous bar closed; the first tick only sets the baseline.
func (r *Runner) closedBars(tick redisx.Tick) []dueBar {
	r.mu.Lock()
	defer r.mu.Unlock()
	var due []dueBar
	for _, rec := range r.active {
		if !slices.Contains(rec.Spec.Assets, tick.Asset) {
			continue
		}
		key, bucket := barKey{rec.ID, tick.Asset}, tick.TS.Truncate(spec.TIMEFRAMES[rec.Spec.Timeframe])
		prev, seen := r.lastBar[key]
		if !seen || bucket.After(prev) {
			r.lastBar[key] = bucket
		}
		if seen && bucket.After(prev) {
			due = append(due, dueBar{rec: rec, asset: tick.Asset, closeTS: bucket})
		}
	}
	return due
}

func (r *Runner) evaluate(ctx context.Context, due dueBar) error {
	closed, err := r.closedCandles(ctx, due)
	if err != nil || len(closed) == 0 {
		return err
	}
	signals, err := due.rec.Signals(ctx, r.python, closed)
	if err != nil {
		return err
	}
	sig := signals[len(signals)-1]
	if !r.isNewAction(barKey{due.rec.ID, due.asset}, sig.Action) {
		return nil
	}
	px := closed[len(closed)-1].Close
	if err := r.publish(ctx, due, sig, px); err != nil {
		return err
	}
	if due.rec.Spec.RequireCommittee {
		return nil
	}
	return r.propose(ctx, due, sig, px)
}

func (r *Runner) closedCandles(ctx context.Context, due dueBar) ([]eval.Candle, error) {
	tf := spec.TIMEFRAMES[due.rec.Spec.Timeframe]
	candles, err := r.history.History(ctx, due.asset, due.rec.Spec.Timeframe, due.closeTS.Add(-WARMUP_BARS*tf), due.closeTS)
	if err != nil {
		return nil, err
	}
	// Market data may include the still-forming bar; drop it so evaluation sees closed bars only.
	return slices.DeleteFunc(candles, func(c eval.Candle) bool { return c.TS.Add(tf).After(due.closeTS) }), nil
}

// Emits only on a change of direction so a condition that stays true does not re-signal every bar.
func (r *Runner) isNewAction(key barKey, action string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if action == eval.Hold || r.lastAction[key] == action {
		return false
	}
	r.lastAction[key] = action
	return true
}

func (r *Runner) publish(ctx context.Context, due dueBar, sig eval.Signal, px float64) error {
	payload := map[string]any{
		"strategy_id": due.rec.ID, "name": due.rec.Name, "asset": due.asset, "signal": sig.Action,
		"px": formatPrice(px), "bar_close": due.closeTS, "stop": sig.Stop, "target": sig.Target, "reason": sig.Reason,
		"mode": due.rec.Mode, "require_committee": due.rec.Spec.RequireCommittee,
	}
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		_, err := events.Publish(ctx, tx, events.Draft{Source: SOURCE, Type: events.StrategySignal, Payload: payload})
		return err
	})
}

func (r *Runner) Run(ctx context.Context, rdb *redis.Client) error {
	if err := r.Reload(ctx); err != nil {
		return err
	}
	reloadCtx, stopReload := context.WithCancel(ctx)
	defer stopReload()
	go r.reloadLoop(reloadCtx)
	sub := redisx.SubscribeTicks(ctx, rdb, "*", "*")
	defer sub.Close()
	for {
		tick, err := sub.Next(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("runner: ticks: %w", err)
		}
		if err := r.HandleTick(ctx, tick); err != nil {
			slog.Warn("runner: evaluation failed", "err", err)
		}
	}
}

func (r *Runner) reloadLoop(ctx context.Context) {
	ticker := time.NewTicker(RELOAD_INTERVAL)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := r.Reload(ctx); err != nil {
				slog.Warn("runner: reload failed", "err", err)
			}
		}
	}
}
