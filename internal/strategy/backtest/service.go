package backtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	StatusRunning = "running"
	StatusDone    = "done"
	StatusFailed  = "failed"

	RUN_TIMEOUT         = 10 * time.Minute
	MAX_CONCURRENT_RUNS = 2
	FAIL_WRITE_TIMEOUT  = 5 * time.Second
)

var ErrNotFound = errors.New("backtest: not found")

type Record struct {
	ID     int64           `json:"id"`
	Status string          `json:"status"`
	Report json.RawMessage `json:"report,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type failure struct {
	Error string `json:"error"`
}

// Service runs backtests detached from the request; base bounds their lifetime to the process.
type Service struct {
	base   context.Context
	db     *pgxpool.Pool
	engine Engine
	slots  chan struct{}
}

func NewService(base context.Context, pool *pgxpool.Pool, engine Engine) *Service {
	return &Service{base: base, db: pool, engine: engine, slots: make(chan struct{}, MAX_CONCURRENT_RUNS)}
}

func (s *Service) Start(ctx context.Context, st Strategy, from, to time.Time) (int64, error) {
	var id int64
	err := s.db.QueryRow(ctx, `INSERT INTO strategy.backtests (strategy, range_from, range_to) VALUES ($1, $2, $3) RETURNING id`,
		st, from, to).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("backtest: create: %w", err)
	}
	go s.run(id, st, from, to)
	return id, nil
}

// Queued runs wait for a slot; the timeout starts once a slot is held.
func (s *Service) run(id int64, st Strategy, from, to time.Time) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-s.base.Done():
		s.fail(id, s.base.Err())
		return
	}
	ctx, cancel := context.WithTimeout(s.base, RUN_TIMEOUT)
	defer cancel()
	rep, err := s.engine.Run(ctx, st, from, to)
	if err == nil {
		err = s.finish(ctx, id, rep)
	}
	if err != nil {
		s.fail(id, err)
	}
}

func (s *Service) finish(ctx context.Context, id int64, rep Report) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for _, tr := range rep.TradeList {
			if err := insertTrade(ctx, tx, id, tr); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE strategy.backtests SET status = $2, report = $3 WHERE id = $1`, id, StatusDone, rep)
		return err
	})
}

func insertTrade(ctx context.Context, tx pgx.Tx, id int64, tr Trade) error {
	const insert = `INSERT INTO strategy.backtest_trades (backtest_id, ts, side, qty, price, pnl) VALUES ($1, $2, $3, $4, $5, $6)`
	if _, err := tx.Exec(ctx, insert, id, tr.EntryTS, "buy", tr.Qty, tr.EntryPx, nil); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, insert, id, tr.ExitTS, "sell", tr.Qty, tr.ExitPx, tr.PnL)
	return err
}

// Uses a fresh context so a timed-out run can still be marked failed.
func (s *Service) fail(id int64, cause error) {
	ctx, cancel := context.WithTimeout(context.Background(), FAIL_WRITE_TIMEOUT)
	defer cancel()
	_, err := s.db.Exec(ctx, `UPDATE strategy.backtests SET status = $2, report = $3 WHERE id = $1`,
		id, StatusFailed, failure{Error: cause.Error()})
	if err != nil {
		slog.Error("backtest: mark failed", "id", id, "err", err)
	}
}

func (s *Service) Get(ctx context.Context, id int64) (Record, error) {
	rec := Record{ID: id}
	err := s.db.QueryRow(ctx, `SELECT status, report FROM strategy.backtests WHERE id = $1`, id).Scan(&rec.Status, &rec.Report)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, ErrNotFound
	}
	if err != nil {
		return Record{}, fmt.Errorf("backtest: get: %w", err)
	}
	if rec.Status == StatusFailed {
		var f failure
		_ = json.Unmarshal(rec.Report, &f)
		rec.Error, rec.Report = f.Error, nil
	}
	return rec, nil
}
