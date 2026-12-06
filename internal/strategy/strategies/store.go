package strategies

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/strategy/backtest"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

const (
	StatusActive  = "active"
	StatusStopped = "stopped"
	ModePaper     = "paper"
	ModeLive      = "live"

	selectRecord = `SELECT id, name, kind, spec, coalesce(source, ''), mode, status, created_at FROM strategy.strategies`
)

var ErrNotFound = errors.New("strategies: not found")

type Record struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Mode      string    `json:"mode"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	backtest.Strategy
}

type Store struct{ DB *pgxpool.Pool }

func (s Store) Create(ctx context.Context, name string, st backtest.Strategy) (Record, error) {
	var source *string
	if st.Source != "" {
		source = &st.Source
	}
	row := s.DB.QueryRow(ctx, `INSERT INTO strategy.strategies (name, kind, spec, source) VALUES ($1, $2, $3, $4)
		RETURNING id, name, kind, spec, coalesce(source, ''), mode, status, created_at`, name, st.Kind, st.Spec, source)
	return scanRecord(row)
}

func (s Store) Get(ctx context.Context, id int64) (Record, error) {
	r, err := scanRecord(s.DB.QueryRow(ctx, selectRecord+` WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, ErrNotFound
	}
	return r, err
}

func (s Store) List(ctx context.Context) ([]Record, error) {
	return s.query(ctx, selectRecord+` ORDER BY id`)
}

func (s Store) Active(ctx context.Context) ([]Record, error) {
	return s.query(ctx, selectRecord+` WHERE status = $1 ORDER BY id`, StatusActive)
}

func (s Store) Stop(ctx context.Context, id int64) error {
	tag, err := s.DB.Exec(ctx, `UPDATE strategy.strategies SET status = $2 WHERE id = $1`, id, StatusStopped)
	if err != nil {
		return fmt.Errorf("strategies: stop: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s Store) query(ctx context.Context, sql string, args ...any) ([]Record, error) {
	rows, err := s.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("strategies: query: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Record, error) { return scanRecord(row) })
}

func scanRecord(row pgx.Row) (Record, error) {
	var r Record
	var s *spec.Spec
	err := row.Scan(&r.ID, &r.Name, &r.Kind, &s, &r.Source, &r.Mode, &r.Status, &r.CreatedAt)
	if s != nil {
		r.Spec = *s
	}
	r.CreatedAt = r.CreatedAt.UTC()
	return r, err
}
