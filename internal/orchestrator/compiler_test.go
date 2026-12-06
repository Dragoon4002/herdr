package orchestrator

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/snehendu098/herdr/internal/llm/llmtest"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

type fakeValidator struct{ spec json.RawMessage }

func (f *fakeValidator) Validate(_ context.Context, spec json.RawMessage) (svc.Validation, error) {
	f.spec = spec
	return svc.Validation{Valid: true}, nil
}

func TestCompileStrategyValidatesSpec(t *testing.T) {
	spec := `{"assets":["HBAR"],"venue":"saucerswap","timeframe":"1h","indicators":{"rsi":{"type":"rsi","params":{"period":14}}},
		"entry":{"all":[{"left":"rsi","op":"<","right":30}]},"exit":{"any":[{"left":"rsi","op":">","right":70}]},
		"sizing":{"type":"risk_pct","value":"0.01"},"require_committee":false}`
	m := llmtest.New("", llmtest.Text(spec))
	v := &fakeValidator{}
	got, err := CompileStrategy(t.Context(), m, v, "buy HBAR when RSI under 30, sell over 70")
	if err != nil || !got.Valid {
		t.Fatalf("got %+v err %v", got, err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(v.spec, &parsed); err != nil || parsed["venue"] != "saucerswap" {
		t.Fatalf("validated spec %s", v.spec)
	}
	if m.Calls()[0] != "Strategy compiler" {
		t.Fatalf("calls %v", m.Calls())
	}
}
