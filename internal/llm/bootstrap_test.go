package llm

import (
	"testing"

	"github.com/snehendu098/herdr/internal/llm/llmtest"
)

func TestBootstrapGroqOnceOnFreshInstall(t *testing.T) {
	s, pool := setupStore(t)
	ctx := t.Context()
	if ok, err := s.BootstrapGroq(ctx, ""); ok || err != nil {
		t.Fatalf("empty key must skip, ok=%v err=%v", ok, err)
	}
	if ok, err := s.BootstrapGroq(ctx, "gsk_env"); !ok || err != nil {
		t.Fatalf("fresh install must bootstrap, ok=%v err=%v", ok, err)
	}
	llmtest.AssertNoPlaintext(t, pool, "gsk_env")
	b, err := s.Resolve(ctx, DEFAULT_ROLE)
	c := b.Conn
	if err != nil || b.Model != "qwen/qwen3.8-27b" || c.Name != "Groq" || c.Type != TypeOpenAI || c.BaseURL != GROQ_BASE_URL ||
		c.APIKey != "gsk_env" || c.ExtraParams["reasoning_format"] != "hidden" || c.MaxConcurrency != 3 || c.Budget() != DEFAULT_DAILY_BUDGET {
		t.Fatalf("binding %+v err %v", b, err)
	}
	if ok, err := s.BootstrapGroq(ctx, "gsk_env"); ok || err != nil {
		t.Fatalf("second boot must skip, ok=%v err=%v", ok, err)
	}
}

func TestBootstrapGroqNeverTouchesUserConnections(t *testing.T) {
	s, _ := setupStore(t)
	ctx := t.Context()
	id, err := s.CreateConnection(ctx, Connection{Name: "mine", Type: TypeOpenAI, BaseURL: "http://ollama:11434/v1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteConnection(ctx, id); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.BootstrapGroq(ctx, "gsk_env"); ok || err != nil {
		t.Fatalf("an install that ever had a connection must skip, ok=%v err=%v", ok, err)
	}
}
