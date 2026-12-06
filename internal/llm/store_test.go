package llm

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/llm/llmtest"
)

func setupStore(t *testing.T) (*Store, *pgxpool.Pool) {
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
	return NewStore(pool, llmtest.Secrets(t, pool)), pool
}

func TestStoreEncryptsKeyAndResolvesRole(t *testing.T) {
	s, pool := setupStore(t)
	ctx := t.Context()
	id, err := s.CreateConnection(ctx, Connection{Name: "groq", Type: TypeOpenAI, BaseURL: "https://api.groq.com/openai/v1",
		APIKey: "gsk_secret", Headers: map[string]string{"x": "y"}, ExtraParams: map[string]any{"reasoning_format": "hidden"},
		MaxConcurrency: 3, DailyTokenBudget: 5000})
	if err != nil {
		t.Fatal(err)
	}
	llmtest.AssertNoPlaintext(t, pool, "gsk_secret")
	if _, err := s.Resolve(ctx, "pm"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("unbound err = %v", err)
	}
	if err := s.SetRole(ctx, "pm", id, "qwen3"); err != nil {
		t.Fatal(err)
	}
	b, err := s.Resolve(ctx, "pm")
	if err != nil || b.Model != "qwen3" || b.Conn.APIKey != "gsk_secret" || b.Conn.Headers["x"] != "y" ||
		b.Conn.ExtraParams["reasoning_format"] != "hidden" || b.Conn.MaxConcurrency != 3 || b.Conn.DailyTokenBudget != 5000 {
		t.Fatalf("binding %+v err %v", b, err)
	}
}

func TestStoreUsageLedger(t *testing.T) {
	s, _ := setupStore(t)
	ctx := t.Context()
	id, _ := s.CreateConnection(ctx, Connection{Name: "local", Type: TypeOpenAI, BaseURL: "http://ollama:11434/v1"})
	_ = s.Reserve(ctx, id, "pm", 500, 0)
	_ = s.Settle(ctx, id, "pm", 500, 100, 20)
	_ = s.Reserve(ctx, id, "pm", 50, 0)
	_ = s.Settle(ctx, id, "pm", 50, 10, 2)
	_ = s.Reserve(ctx, id, "analyst", 10, 0)
	_ = s.Settle(ctx, id, "analyst", 10, 5, 5)
	if err := s.Reserve(ctx, id, "pm", 59, 200); !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("142 used + 59 over 200 budget: err %v", err)
	}
	rows, err := s.Usage(ctx, time.Now().UTC())
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}

func TestEventNotifierPublishesOncePerWindow(t *testing.T) {
	_, pool := setupStore(t)
	notify := EventNotifier(pool)
	notify(t.Context(), events.LLMUnavailable, map[string]any{"connection_id": 1})
	notify(t.Context(), events.LLMUnavailable, map[string]any{"connection_id": 1})
	var n int
	_ = pool.QueryRow(t.Context(), `SELECT count(*) FROM shared.events WHERE type = $1`, events.LLMUnavailable).Scan(&n)
	if n != 1 {
		t.Fatalf("events = %d", n)
	}
}

func TestConcurrentReservationsNeverOverspend(t *testing.T) {
	s, _ := setupStore(t)
	ctx := t.Context()
	id, _ := s.CreateConnection(ctx, Connection{Name: "c", Type: TypeOpenAI, BaseURL: "http://x"})
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if s.Reserve(ctx, id, "pm", 200, 1000) == nil {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 5 {
		t.Fatalf("%d reservations of 200 fit a 1000 budget", ok.Load())
	}
}

func TestConnectionsTableHoldsNoCiphertextColumns(t *testing.T) {
	_, pool := setupStore(t)
	rows, err := pool.Query(t.Context(), `SELECT column_name::text FROM information_schema.columns
		WHERE table_schema = 'agent' AND table_name = 'llm_connections' AND column_name LIKE '%ciphertext'`)
	if err != nil {
		t.Fatal(err)
	}
	cols, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(cols) != 0 {
		t.Fatalf("legacy ciphertext columns %v err %v", cols, err)
	}
}
