package events

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
)

func setup(t *testing.T) *pgxpool.Pool {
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

func publish(t *testing.T, pool *pgxpool.Pool, d Draft) int64 {
	t.Helper()
	var id int64
	err := pgx.BeginFunc(context.Background(), pool, func(tx pgx.Tx) error {
		var err error
		id, err = Publish(context.Background(), tx, d)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func collect(t *testing.T, pool *pgxpool.Pool, consumer string, types ...string) []Event {
	t.Helper()
	var got []Event
	err := Drain(context.Background(), pool, consumer, types, func(_ context.Context, e Event) error {
		got = append(got, e)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPublishAndDrain(t *testing.T) {
	pool := setup(t)
	publish(t, pool, Draft{Source: "executor", Type: OrderFilled, Payload: map[string]any{"order_id": 7}})

	got := collect(t, pool, "test")
	if len(got) != 1 || got[0].Type != OrderFilled || got[0].Depth != 0 {
		t.Fatalf("got %+v", got)
	}
	var payload map[string]int
	if err := json.Unmarshal(got[0].Payload, &payload); err != nil || payload["order_id"] != 7 {
		t.Fatalf("payload %s", got[0].Payload)
	}
	if again := collect(t, pool, "test"); len(again) != 0 {
		t.Fatalf("cursor not advanced: %+v", again)
	}
}

func TestRolledBackEventIsNeverSeen(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	_ = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := Publish(ctx, tx, Draft{Source: "executor", Type: OrderFilled}); err != nil {
			t.Fatal(err)
		}
		return errors.New("rollback")
	})
	if got := collect(t, pool, "test"); len(got) != 0 {
		t.Fatalf("rolled back event leaked: %+v", got)
	}
}

func TestTypeFilterStillAdvancesCursor(t *testing.T) {
	pool := setup(t)
	publish(t, pool, Draft{Source: "strategy", Type: MonitorFired})
	publish(t, pool, Draft{Source: "executor", Type: OrderFilled})

	got := collect(t, pool, "orch", MonitorFired)
	if len(got) != 1 || got[0].Type != MonitorFired {
		t.Fatalf("got %+v", got)
	}
	if again := collect(t, pool, "orch", MonitorFired); len(again) != 0 {
		t.Fatalf("replayed: %+v", again)
	}
}

func TestHandlerErrorKeepsEventForRetry(t *testing.T) {
	pool := setup(t)
	publish(t, pool, Draft{Source: "strategy", Type: MonitorFired})

	err := Drain(context.Background(), pool, "flaky", nil, func(context.Context, Event) error {
		return errors.New("boom")
	})
	if err == nil {
		t.Fatal("want handler error")
	}
	if got := collect(t, pool, "flaky"); len(got) != 1 {
		t.Fatalf("event lost after failure: %+v", got)
	}
}

func TestCausedByIncrementsDepth(t *testing.T) {
	pool := setup(t)
	publish(t, pool, Draft{Source: "strategy", Type: MonitorFired})
	parent := collect(t, pool, "a")[0]

	publish(t, pool, Draft{Source: "executor", Type: OrderFilled}.CausedBy(parent))
	child := collect(t, pool, "a")[0]
	if child.Depth != 1 || child.CauseID == nil || *child.CauseID != parent.ID {
		t.Fatalf("child %+v", child)
	}
}

func TestConsumeWakesOnNotify(t *testing.T) {
	pool := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	seen := make(chan Event, 1)
	go func() {
		_ = Consume(ctx, pool, "live", []string{RiskBreach}, func(_ context.Context, e Event) error {
			seen <- e
			return nil
		})
	}()
	time.Sleep(500 * time.Millisecond)
	publish(t, pool, Draft{Source: "executor", Type: RiskBreach, Severity: Critical})

	select {
	case e := <-seen:
		if e.Severity != Critical {
			t.Fatalf("severity %q", e.Severity)
		}
	case <-ctx.Done():
		t.Fatal("notify not received")
	}
}
