package schedule

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/robfig/cron/v3"

	"github.com/snehendu098/herdr/internal/events"
)

const (
	SOURCE           = "strategy"
	MorningBrief     = "morning_brief"
	DailySettle      = "daily_settle"
	WeeklyRebacktest = "weekly_rebacktest"
	JOB_TIMEOUT      = 5 * time.Minute
)

var (
	DEFAULTS = []Entry{
		{Cron: "0 8 * * *", Job: MorningBrief},
		{Cron: "0 0 * * *", Job: DailySettle},
		{Cron: "0 3 * * 1", Job: WeeklyRebacktest},
	}
	jobPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
)

type Entry struct {
	Cron    string     `json:"cron"`
	Job     string     `json:"job"`
	LastRun *time.Time `json:"last_run,omitempty"`
}

func (e Entry) Validate() error {
	if !jobPattern.MatchString(e.Job) {
		return errors.New("job must match " + jobPattern.String())
	}
	if _, err := cron.ParseStandard(e.Cron); err != nil {
		return fmt.Errorf("cron: %w", err)
	}
	return nil
}

// Hook runs in-process work for a job after its schedule.tick is published.
type Hook func(ctx context.Context) error

type Scheduler struct {
	db      *pgxpool.Pool
	hooks   map[string]Hook
	cron    *cron.Cron
	mu      sync.Mutex
	entries map[string]cron.EntryID
}

func New(pool *pgxpool.Pool, hooks map[string]Hook) *Scheduler {
	return &Scheduler{db: pool, hooks: hooks, cron: cron.New(cron.WithLocation(time.UTC)), entries: map[string]cron.EntryID{}}
}

func (s *Scheduler) Start(ctx context.Context) error {
	for _, d := range DEFAULTS {
		if _, err := s.db.Exec(ctx, `INSERT INTO strategy.schedules (cron, job) VALUES ($1, $2) ON CONFLICT (job) DO NOTHING`, d.Cron, d.Job); err != nil {
			return fmt.Errorf("schedule: seed: %w", err)
		}
	}
	entries, err := s.List(ctx)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := s.register(e); err != nil {
			return err
		}
	}
	s.cron.Start()
	return nil
}

func (s *Scheduler) Stop() { <-s.cron.Stop().Done() }

func (s *Scheduler) Upsert(ctx context.Context, e Entry) error {
	if err := e.Validate(); err != nil {
		return err
	}
	_, err := s.db.Exec(ctx, `INSERT INTO strategy.schedules (cron, job) VALUES ($1, $2) ON CONFLICT (job) DO UPDATE SET cron = EXCLUDED.cron`, e.Cron, e.Job)
	if err != nil {
		return fmt.Errorf("schedule: upsert: %w", err)
	}
	return s.register(e)
}

func (s *Scheduler) List(ctx context.Context) ([]Entry, error) {
	rows, err := s.db.Query(ctx, `SELECT cron, job, last_run FROM strategy.schedules ORDER BY job`)
	if err != nil {
		return nil, fmt.Errorf("schedule: list: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Entry])
}

func (s *Scheduler) register(e Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := s.entries[e.Job]; ok {
		s.cron.Remove(id)
	}
	id, err := s.cron.AddFunc(e.Cron, func() { s.fire(e.Job) })
	if err != nil {
		return fmt.Errorf("schedule: %s: %w", e.Job, err)
	}
	s.entries[e.Job] = id
	return nil
}

func (s *Scheduler) fire(job string) {
	ctx, cancel := context.WithTimeout(context.Background(), JOB_TIMEOUT)
	defer cancel()
	if err := s.publishTick(ctx, job); err != nil {
		slog.Error("schedule: tick failed", "job", job, "err", err)
		return
	}
	if hook, ok := s.hooks[job]; ok {
		if err := hook(ctx); err != nil {
			slog.Error("schedule: hook failed", "job", job, "err", err)
		}
	}
}

func (s *Scheduler) publishTick(ctx context.Context, job string) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE strategy.schedules SET last_run = now() WHERE job = $1`, job); err != nil {
			return err
		}
		_, err := events.Publish(ctx, tx, events.Draft{Source: SOURCE, Type: events.ScheduleTick, Payload: map[string]string{"job": job}})
		return err
	})
}
