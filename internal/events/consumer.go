package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	BATCH_SIZE    = 100
	POLL_INTERVAL = 5 * time.Second
)

type Handler func(context.Context, Event) error

// Consume delivers at least once: a handler failure leaves the event for the next drain.
func Consume(ctx context.Context, pool *pgxpool.Pool, consumer string, types []string, handle Handler) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("events: acquire: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "LISTEN "+NOTIFY_CHANNEL); err != nil {
		return fmt.Errorf("events: listen: %w", err)
	}
	for {
		// A failing handler is retried on the next wake, not in a hot loop.
		if err := Drain(ctx, pool, consumer, types, handle); err != nil && ctx.Err() == nil {
			slog.Warn("events: drain failed", "consumer", consumer, "err", err)
		}
		if err := waitForWake(ctx, conn.Conn()); err != nil {
			return err
		}
	}
}

func waitForWake(ctx context.Context, conn *pgx.Conn) error {
	waitCtx, cancel := context.WithTimeout(ctx, POLL_INTERVAL)
	defer cancel()
	_, err := conn.WaitForNotification(waitCtx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("events: wait: %w", err)
	}
	return nil
}

func Drain(ctx context.Context, pool *pgxpool.Pool, consumer string, types []string, handle Handler) error {
	cursor, err := loadCursor(ctx, pool, consumer)
	if err != nil {
		return err
	}
	for {
		batch, err := fetchAfter(ctx, pool, cursor)
		if err != nil || len(batch) == 0 {
			return err
		}
		for _, e := range batch {
			if err := deliver(ctx, e, types, handle); err != nil {
				return err
			}
			if err := saveCursor(ctx, pool, consumer, e.ID); err != nil {
				return err
			}
			cursor = e.ID
		}
	}
}

func deliver(ctx context.Context, e Event, types []string, handle Handler) error {
	if len(types) > 0 && !slices.Contains(types, e.Type) {
		return nil
	}
	if err := handle(ctx, e); err != nil {
		return fmt.Errorf("events: handle %d %s: %w", e.ID, e.Type, err)
	}
	return nil
}

func loadCursor(ctx context.Context, pool *pgxpool.Pool, consumer string) (int64, error) {
	var cursor int64
	err := pool.QueryRow(ctx, `INSERT INTO shared.consumer_cursors (consumer) VALUES ($1)
		ON CONFLICT (consumer) DO UPDATE SET consumer = EXCLUDED.consumer
		RETURNING last_event_id`, consumer).Scan(&cursor)
	if err != nil {
		return 0, fmt.Errorf("events: cursor: %w", err)
	}
	return cursor, nil
}

func saveCursor(ctx context.Context, pool *pgxpool.Pool, consumer string, id int64) error {
	_, err := pool.Exec(ctx, `UPDATE shared.consumer_cursors SET last_event_id = $2 WHERE consumer = $1`, consumer, id)
	if err != nil {
		return fmt.Errorf("events: save cursor: %w", err)
	}
	return nil
}

func fetchAfter(ctx context.Context, pool *pgxpool.Pool, cursor int64) ([]Event, error) {
	rows, err := pool.Query(ctx, `SELECT id, ts, source, type, severity, payload, cause_id, depth
		FROM shared.events WHERE id > $1 ORDER BY id LIMIT $2`, cursor, BATCH_SIZE)
	if err != nil {
		return nil, fmt.Errorf("events: fetch: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) {
		var e Event
		err := row.Scan(&e.ID, &e.TS, &e.Source, &e.Type, &e.Severity, &e.Payload, &e.CauseID, &e.Depth)
		return e, err
	})
}
