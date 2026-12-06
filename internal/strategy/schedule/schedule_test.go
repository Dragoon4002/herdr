package schedule

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/events"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool, err := db.Connect(ctx, dbtest.StartPostgres(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func ticks(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	var jobs []string
	_ = events.Drain(context.Background(), pool, "test", []string{events.ScheduleTick}, func(_ context.Context, e events.Event) error {
		var p struct{ Job string }
		_ = json.Unmarshal(e.Payload, &p)
		jobs = append(jobs, p.Job)
		return nil
	})
	return jobs
}

func TestValidate(t *testing.T) {
	bad := []Entry{{Cron: "nope", Job: "x"}, {Cron: "0 8 * * *", Job: "Bad Job"}, {Cron: "", Job: "x"}}
	for _, e := range bad {
		if e.Validate() == nil {
			t.Fatalf("accepted %+v", e)
		}
	}
	if err := (Entry{Cron: "0 8 * * *", Job: MorningBrief}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestStartSeedsDefaults(t *testing.T) {
	pool := testPool(t)
	s := New(pool, nil)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	entries, err := s.List(context.Background())
	if err != nil || len(entries) != len(DEFAULTS) {
		t.Fatalf("entries %+v err %v", entries, err)
	}
}

func TestUpsertedJobFiresAndRunsHook(t *testing.T) {
	pool := testPool(t)
	hooked := make(chan struct{}, 10)
	s := New(pool, map[string]Hook{"fast": func(context.Context) error { hooked <- struct{}{}; return nil }})
	ctx := context.Background()
	if err := s.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	if err := s.Upsert(ctx, Entry{Cron: "@every 1s", Job: "fast"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-hooked:
	case <-time.After(5 * time.Second):
		t.Fatal("job never fired")
	}
	if jobs := ticks(t, pool); len(jobs) == 0 || jobs[0] != "fast" {
		t.Fatalf("ticks %v", jobs)
	}
	if err := s.Upsert(ctx, Entry{Cron: "0 0 1 1 *", Job: "fast"}); err != nil {
		t.Fatal(err)
	}
	entries, _ := s.List(ctx)
	for _, e := range entries {
		if e.Job == "fast" && (e.Cron != "0 0 1 1 *" || e.LastRun == nil) {
			t.Fatalf("entry %+v", e)
		}
	}
}
