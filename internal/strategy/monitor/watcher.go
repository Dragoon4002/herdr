package monitor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/redisx"
)

const (
	SOURCE          = "strategy"
	RELOAD_INTERVAL = 5 * time.Second
)

// ponytail: one lock across all monitors and their DB writes; shard by asset if tick volume grows.
type Watcher struct {
	db       *pgxpool.Pool
	mu       sync.Mutex
	monitors []*Monitor
}

func NewWatcher(pool *pgxpool.Pool) *Watcher { return &Watcher{db: pool} }

// Holds the lock across the read so a concurrent fire cannot be overwritten by a stale snapshot.
func (w *Watcher) Reload(ctx context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	all, err := Store{DB: w.db}.List(ctx)
	if err != nil {
		return err
	}
	active := make([]*Monitor, 0, len(all))
	for i := range all {
		if all[i].Status != StatusDisabled {
			active = append(active, &all[i])
		}
	}
	w.monitors = active
	return nil
}

func (w *Watcher) HandleTick(ctx context.Context, tick redisx.Tick) error {
	px, err := strconv.ParseFloat(tick.Px, 64)
	if err != nil || time.Since(tick.TS) > redisx.PRICE_TTL {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	var errs []error
	for _, m := range w.monitors {
		if err := w.observe(ctx, m, tick, px); err != nil {
			errs = append(errs, fmt.Errorf("monitor %d: %w", m.ID, err))
		}
	}
	return errors.Join(errs...)
}

// Works on a copy so a failed write leaves the in-memory state unchanged and the tick can fire again.
func (w *Watcher) observe(ctx context.Context, m *Monitor, tick redisx.Tick, px float64) error {
	if !matches(m.Condition, tick) {
		return nil
	}
	next := *m
	fired := next.Observe(px, tick.TS)
	if next.Status == m.Status {
		return nil
	}
	if err := w.persist(ctx, next, tick, fired); err != nil {
		return err
	}
	*m = next
	return nil
}

func matches(c Condition, tick redisx.Tick) bool {
	return c.Asset == tick.Asset && (c.Venue == "" || c.Venue == tick.Venue)
}

func (w *Watcher) persist(ctx context.Context, m Monitor, tick redisx.Tick, fired bool) error {
	return pgx.BeginFunc(ctx, w.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE strategy.monitors SET status = $2, last_fired = $3 WHERE id = $1`, m.ID, m.Status, m.LastFired)
		if err == nil && tag.RowsAffected() == 0 {
			err = ErrNotFound
		}
		if err != nil || !fired {
			return err
		}
		_, err = events.Publish(ctx, tx, events.Draft{Source: SOURCE, Type: events.MonitorFired, Payload: map[string]any{
			"monitor_id": m.ID, "source": fmt.Sprintf("rule:monitor:%d", m.ID), "asset": tick.Asset, "venue": tick.Venue, "px": tick.Px,
			"condition": m.Condition, "action": m.Action,
		}})
		return err
	})
}

func (w *Watcher) Run(ctx context.Context, rdb *redis.Client) error {
	if err := w.Reload(ctx); err != nil {
		return err
	}
	reloadCtx, stopReload := context.WithCancel(ctx)
	defer stopReload()
	go w.reloadLoop(reloadCtx)
	sub := redisx.SubscribeTicks(ctx, rdb, "*", "*")
	defer sub.Close()
	for {
		tick, err := sub.Next(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("monitor: ticks: %w", err)
		}
		if err := w.HandleTick(ctx, tick); err != nil {
			slog.Warn("monitor: tick failed", "asset", tick.Asset, "err", err)
		}
	}
}

func (w *Watcher) reloadLoop(ctx context.Context) {
	ticker := time.NewTicker(RELOAD_INTERVAL)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.Reload(ctx); err != nil {
				slog.Warn("monitor: reload failed", "err", err)
			}
		}
	}
}
