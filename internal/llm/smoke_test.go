package llm

import (
	"context"
	"os"
	"testing"
)

// Opt-in: HERDR_LLM_SMOKE_BASE_URL + HERDR_LLM_SMOKE_MODEL (+ _API_KEY, _TYPE) hit a real provider.
func TestSmokeRealProvider(t *testing.T) {
	base, modelName := os.Getenv("HERDR_LLM_SMOKE_BASE_URL"), os.Getenv("HERDR_LLM_SMOKE_MODEL")
	if base == "" || modelName == "" {
		t.Skip("set HERDR_LLM_SMOKE_BASE_URL and HERDR_LLM_SMOKE_MODEL to run")
	}
	conn := Connection{ID: 1, Name: "smoke", Type: orDefault(os.Getenv("HERDR_LLM_SMOKE_TYPE"), TypeOpenAI), BaseURL: base, APIKey: os.Getenv("HERDR_LLM_SMOKE_API_KEY")}
	gw := New(fakeResolver{}, &fakeLedger{}, func(context.Context, string, map[string]any) {})
	got := gw.Probe(t.Context(), Binding{Conn: conn, Model: modelName})
	if !got.Tools || !got.JSON {
		t.Fatalf("probe %+v", got)
	}
}
