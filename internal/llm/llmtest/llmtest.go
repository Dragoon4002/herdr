package llmtest

import (
	"context"
	"encoding/json"
	"iter"
	"strings"
	"sync"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

// Model is a deterministic stand-in for an LLM: scripted replies first, then schema-shaped defaults.
type Model struct {
	Verdict string
	mu      sync.Mutex
	script  []*model.LLMResponse
	calls   []string
	reqs    []*model.LLMRequest
}

func New(verdict string, script ...*model.LLMResponse) *Model {
	return &Model{Verdict: verdict, script: script}
}

func (m *Model) Name() string { return "scripted" }

func (m *Model) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		yield(m.next(req), nil)
	}
}

// Calls lists the first line of each request's system instruction, i.e. which agent asked.
func (m *Model) Calls() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string{}, m.calls...)
}

func (m *Model) Requests() []*model.LLMRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]*model.LLMRequest{}, m.reqs...)
}

func (m *Model) Count(title string) int {
	n := 0
	for _, c := range m.Calls() {
		if c == title {
			n++
		}
	}
	return n
}

func (m *Model) next(req *model.LLMRequest) *model.LLMResponse {
	m.mu.Lock()
	defer m.mu.Unlock()
	title := systemTitle(req)
	m.calls = append(m.calls, title)
	m.reqs = append(m.reqs, req)
	if len(m.script) > 0 {
		resp := m.script[0]
		m.script = m.script[1:]
		return resp
	}
	return Text(m.defaultReply(req, title))
}

func (m *Model) defaultReply(req *model.LLMRequest, title string) string {
	if req.Config == nil || req.Config.ResponseSchema == nil {
		return "report from " + title
	}
	props := req.Config.ResponseSchema.Properties
	switch {
	case props["verdict"] != nil:
		return m.verdictJSON()
	case props["signal"] != nil:
		return mustJSON(map[string]any{"legend": title, "signal": "bullish", "confidence": 60, "reasoning": "fits the lens"})
	}
	return "{}"
}

func (m *Model) verdictJSON() string {
	verdict := m.Verdict
	if verdict == "" {
		verdict = "Buy"
	}
	return mustJSON(map[string]any{
		"verdict": verdict, "confidence": 72, "stop": "0.08", "target": "0.12", "size_usd": "20",
		"rationale": "momentum with funding tailwind", "bull_summary": "trend up", "bear_summary": "thin liquidity",
		"summary": "We added a small position after a sharp sell-off. A stop below support caps the downside for investors.",
	})
}

func Text(text string) *model.LLMResponse {
	return &model.LLMResponse{
		Content:       genai.NewContentFromText(text, genai.RoleModel),
		UsageMetadata: &genai.GenerateContentResponseUsageMetadata{PromptTokenCount: 10, CandidatesTokenCount: 5},
		TurnComplete:  true,
	}
}

func ToolCall(id, name string, args map[string]any) *model.LLMResponse {
	return &model.LLMResponse{
		Content:       &genai.Content{Role: genai.RoleModel, Parts: []*genai.Part{{FunctionCall: &genai.FunctionCall{ID: id, Name: name, Args: args}}}},
		UsageMetadata: &genai.GenerateContentResponseUsageMetadata{PromptTokenCount: 10, CandidatesTokenCount: 5},
		TurnComplete:  true,
	}
}

func systemTitle(req *model.LLMRequest) string {
	if req.Config == nil || req.Config.SystemInstruction == nil {
		return ""
	}
	var b strings.Builder
	for _, p := range req.Config.SystemInstruction.Parts {
		b.WriteString(p.Text)
	}
	line, _, _ := strings.Cut(strings.TrimSpace(b.String()), "\n")
	return strings.TrimSpace(strings.TrimPrefix(line, "#"))
}

func mustJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
