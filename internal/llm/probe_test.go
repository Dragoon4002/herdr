package llm

import "testing"

func TestProbeReportsToolsAndJSON(t *testing.T) {
	h := newHarness(t, Connection{}, jsonReply(200, `{"id":"x","object":"chat.completion","created":1,"model":"m",
		"choices":[{"index":0,"finish_reason":"tool_calls","message":{"role":"assistant","content":null,
		"tool_calls":[{"id":"c1","type":"function","function":{"name":"ping","arguments":"{\"echo\":\"herdr\"}"}}]}}],
		"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`), openAIText(`{"ok":true}`))
	b, _ := h.gw.resolver.Resolve(t.Context(), "analyst")
	got := h.gw.Probe(t.Context(), b)
	if !got.Tools || !got.JSON || got.Error != "" {
		t.Fatalf("probe %+v", got)
	}
}

func TestProbeReportsFailure(t *testing.T) {
	h := newHarness(t, Connection{}, openAIText("no tools here"))
	b, _ := h.gw.resolver.Resolve(t.Context(), "analyst")
	if got := h.gw.Probe(t.Context(), b); got.Tools {
		t.Fatalf("probe %+v", got)
	}
}
