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
	RELOAD_INTERVAL = 5 * time.Second
	// Fetch extra bars so gaps in market data still leave a full window.
	FETCH_SLACK_BARS = 50
)

type Executor interface {
	Propose(ctx context.Context, a upstream.Action) (upstream.ProposeResult, error)
	Portfolio(ctx context.Context, mode string) (upstream.Portfolio, error)
}

type TokenKinds interface {
	Kinds(ctx context.Context) (map[string]string, error)
}

type Deps struct {
	DB       *pgxpool.Pool
	History  backtest.HistoryFetcher
	Python   backtest.PythonRunner
	Executor Executor
	Tokens   TokenKinds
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

func (d dueBar) key() barKey { return barKey{d.rec.ID, d.asset} }

// decision is one published signal on its way to the executor.
type decision struct {
	dueBar
	sig     eval.Signal
	px      float64
	eventID int64
}

// ponytail: evaluations run inline on the tick loop; move to a worker pool if many strategies share a bar close.
type Runner struct {
	Deps
	mu         sync.Mutex
	active     []strategies.Record
	lastBar    map[barKey]time.Time
	lastAction map[barKey]string
}

func New(d Deps) *Runner {
	return &Runner{Deps: d, lastBar: map[barKey]time.Time{}, lastAction: map[barKey]string{}}
}

func (r *Runner) Reload(ctx context.Context) error {
	active, err := strategies.Store{DB: r.DB}.Active(ctx)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.active = active
	r.mu.Unlock()
	return nil
}

// A failed bar stays due, so the next tick in the same bucket retries it.
func (r *Runner) HandleTick(ctx context.Context, tick redisx.Tick) error {
	var errs []error
	for _, due := range r.closedBars(tick) {
		if err := r.evaluate(ctx, due); err != nil {
			errs = append(errs, fmt.Errorf("strategy %d %s: %w", due.rec.ID, due.asset, err))
			continue
		}
		r.markEvaluated(due)
	}
	return errors.Join(errs...)
}

// A tick in a newer timeframe bucket means the previous bar closed; the first tick only sets the baseline.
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
		if !seen {
			r.lastBar[key] = bucket
		}
		if seen && bucket.After(prev) {
			due = append(due, dueBar{rec: rec, asset: tick.Asset, closeTS: bucket})
		}
	}
	return due
}

func (r *Runner) markEvaluated(due dueBar) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastBar[due.key()] = due.closeTS
}

func (r *Runner) evaluate(ctx context.Context, due dueBar) error {
	closed, err := r.closedCandles(ctx, due)
	if err != nil {
		return err
	}
	if len(closed) == 0 {
		slog.Warn("runner: no closed candles", "strategy", due.rec.ID, "asset", due.asset, "bar_close", due.closeTS)
		return nil
	}
	sig, err := due.rec.Latest(ctx, r.Python, closed)
	if err != nil {
		return err
	}
	isNew, err := r.isNewAction(ctx, due.key(), sig.Action)
	if err != nil || !isNew {
		return err
	}
	return r.act(ctx, decision{dueBar: due, sig: sig, px: closed[len(closed)-1].Close})
}

// Direction is only recorded once handled, so a failed proposal is retried on the next bar.
func (r *Runner) act(ctx context.Context, d decision) error {
	var err error
	if d.eventID, err = r.publish(ctx, d); err != nil {
		return err
	}
	if !d.rec.Spec.RequireCommittee {
		if err := r.propose(ctx, d); err != nil {
			slog.Error("runner: propose failed, retrying next bar", "strategy", d.rec.ID, "asset", d.asset, "err", err)
			return nil
		}
	}
	r.setLastAction(d.key(), d.sig.Action)
	return nil
}

func (r *Runner) closedCandles(ctx context.Context, due dueBar) ([]eval.Candle, error) {
	tf := spec.TIMEFRAMES[due.rec.Spec.Timeframe]
	from := due.closeTS.Add(-(spec.WINDOW_BARS + FETCH_SLACK_BARS) * tf)
	candles, err := r.History.History(ctx, due.asset, due.rec.Spec.Timeframe, from, due.closeTS)
	if err != nil {
		return nil, err
	}
	// Market data may include the still-forming bar; drop it so evaluation sees closed bars only.
	return slices.DeleteFunc(candles, func(c eval.Candle) bool { return c.TS.Add(tf).After(due.closeTS) }), nil
}

func (r *Runner) publish(ctx context.Context, d decision) (int64, error) {
	payload := map[string]any{
		"strategy_id": d.rec.ID, "name": d.rec.Name, "asset": d.asset, "signal": d.sig.Action, "source": sourceOf(d.rec.ID),
		"px": formatPrice(d.px), "bar_close": d.closeTS, "stop": d.sig.Stop, "target": d.sig.Target, "reason": d.sig.Reason,
		"mode": d.rec.Mode, "require_committee": d.rec.Spec.RequireCommittee,
	}
	var id int64
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		var err error
		id, err = events.Publish(ctx, tx, events.Draft{Source: SOURCE, Type: events.StrategySignal, Payload: payload})
		return err
	})
	return id, err
}

func sourceOf(strategyID int64) string { return fmt.Sprintf("rule:strategy:%d", strategyID) }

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
