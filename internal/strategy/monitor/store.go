package monitor

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("monitor: not found")

const selectMonitor = `SELECT id, condition, action, extract(epoch FROM cooldown)::float8, status, last_fired FROM strategy.monitors`

type Store struct{ DB *pgxpool.Pool }

func (s Store) Create(ctx context.Context, m Monitor) (Monitor, error) {
	row := s.DB.QueryRow(ctx, `INSERT INTO strategy.monitors (condition, action, cooldown) VALUES ($1, $2, make_interval(secs => $3))
		RETURNING id, condition, action, extract(epoch FROM cooldown)::float8, status, last_fired`,
		m.Condition, m.Action, m.Cooldown.Seconds())
	return scanMonitor(row)
}

func (s Store) Get(ctx context.Context, id int64) (Monitor, error) {
	m, err := scanMonitor(s.DB.QueryRow(ctx, selectMonitor+` WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Monitor{}, ErrNotFound
	}
	return m, err
}

func (s Store) List(ctx context.Context) ([]Monitor, error) {
	rows, err := s.DB.Query(ctx, selectMonitor+` ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("monitor: list: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Monitor, error) { return scanMonitor(row) })
}

func (s Store) Delete(ctx context.Context, id int64) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM strategy.monitors WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("monitor: delete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func scanMonitor(row pgx.Row) (Monitor, error) {
	var m Monitor
	var cooldownSecs float64
	if err := row.Scan(&m.ID, &m.Condition, &m.Action, &cooldownSecs, &m.Status, &m.LastFired); err != nil {
		return Monitor{}, err
	}
	m.Cooldown = time.Duration(cooldownSecs * float64(time.Second))
	if m.LastFired != nil {
		utc := m.LastFired.UTC()
		m.LastFired = &utc
	}
	return m, nil
}
