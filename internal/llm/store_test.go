package llm

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/events"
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
	return NewStore(pool, NewPassphraseCipher("pw")), pool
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
	var raw []byte
	_ = pool.QueryRow(ctx, `SELECT key_ciphertext FROM agent.llm_connections WHERE id = $1`, id).Scan(&raw)
	if len(raw) == 0 || string(raw) == "gsk_secret" {
		t.Fatalf("key stored as %q", raw)
	}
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
	_ = s.Record(ctx, id, "pm", 100, 20)
	_ = s.Record(ctx, id, "pm", 10, 2)
	_ = s.Record(ctx, id, "analyst", 5, 5)
	used, err := s.UsedToday(ctx, id)
	if err != nil || used != 142 {
		t.Fatalf("used=%d err=%v", used, err)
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
