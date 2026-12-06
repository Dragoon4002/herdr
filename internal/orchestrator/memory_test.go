package orchestrator

import (
	"context"
	"strings"
	"testing"
)

type fakeEmbedder struct{}

// Embeds by keyword so similarity is predictable: funding-ish text points one way, earnings the other.
func (fakeEmbedder) Embed(_ context.Context, text string) ([]float32, error) {
	if strings.Contains(text, "funding") {
		return []float32{1, 0, 0}, nil
	}
	return []float32{0, 1, 0}, nil
}

func TestLessonsFullTextFallback(t *testing.T) {
	_, pool := setupDB(t)
	m := NewMemory(pool, nil)
	ctx := t.Context()
	_ = m.SaveLesson(ctx, nil, "Bought into negative funding on a weekend gap and lost 3%", "HBAR", "choppy")
	_ = m.SaveLesson(ctx, nil, "Earnings beat priced in; faded the gap", "NVDA", "up")
	got, err := m.Lessons(ctx, "negative funding weekend", "", 5)
	if err != nil || len(got) != 1 || !strings.Contains(got[0], "weekend") {
		t.Fatalf("lessons %v err %v", got, err)
	}
}

func TestLessonsVectorSearch(t *testing.T) {
	_, pool := setupDB(t)
	m := NewMemory(pool, fakeEmbedder{})
	ctx := t.Context()
	_ = m.SaveLesson(ctx, nil, "earnings gap faded", "NVDA", "up")
	_ = m.SaveLesson(ctx, nil, "funding squeeze reversed", "HBAR", "choppy")
	got, err := m.Lessons(ctx, "funding is extreme", "", 1)
	if err != nil || len(got) != 1 || got[0] != "funding squeeze reversed" {
		t.Fatalf("lessons %v err %v", got, err)
	}
}

func TestDecisionContextAndProfile(t *testing.T) {
	s, pool := setupDB(t)
	m := NewMemory(pool, nil)
	ctx := t.Context()
	id, _ := s.SaveDecision(ctx, Decision{Trigger: []byte(`{}`), Source: "committee", Asset: "HBAR", InputsHash: "h", Verdict: "Buy"})
	_, _ = pool.Exec(ctx, `INSERT INTO agent.outcomes (decision_id, horizon, realized_return) VALUES ($1, '1 day', -0.03)`, id)
	_, _ = pool.Exec(ctx, `INSERT INTO agent.user_profile (key, value) VALUES ('risk_appetite', '"low"')`)
	got := m.DecisionContext(ctx, "HBAR")
	if !strings.Contains(got, "Buy") || !strings.Contains(got, "-0.03") {
		t.Fatalf("context %q", got)
	}
	if p := m.Profile(ctx); !strings.Contains(p, `risk_appetite: "low"`) {
		t.Fatalf("profile %q", p)
	}
}
