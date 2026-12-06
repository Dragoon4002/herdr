package llm

import (
	"context"
	"time"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

const PROBE_ROLE = "probe"

type ProbeResult struct {
	Tools     bool   `json:"tools"`
	JSON      bool   `json:"json"`
	LatencyMS int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

// Probe checks the two capabilities every Herdr role needs: tool calling and structured JSON.
func (g *Gateway) Probe(ctx context.Context, b Binding) ProbeResult {
	p, err := newProvider(b)
	if err != nil {
		return ProbeResult{Error: err.Error()}
	}
	m := &guarded{gw: g, binding: b, role: PROBE_ROLE, provider: p}
	start := time.Now()
	result := ProbeResult{}
	result.Tools, err = probeTools(ctx, m)
	if err == nil {
		result.JSON, err = probeJSON(ctx, m)
	}
	result.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		result.Error = err.Error()
	}
	return result
}

func probeTools(ctx context.Context, m *guarded) (bool, error) {
	req := &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText("Call the ping tool with echo set to herdr.", genai.RoleUser)},
		Config: &genai.GenerateContentConfig{Tools: []*genai.Tool{{FunctionDeclarations: []*genai.FunctionDeclaration{{
			Name: "ping", Description: "Connectivity check.",
			ParametersJsonSchema: map[string]any{"type": "object", "properties": map[string]any{"echo": map[string]any{"type": "string"}}, "required": []string{"echo"}},
		}}}}},
	}
	resp, err := m.generate(ctx, req)
	if err != nil {
		return false, err
	}
	for _, p := range resp.Content.Parts {
		if p.FunctionCall != nil && p.FunctionCall.Name == "ping" {
			return true, nil
		}
	}
	return false, nil
}

func probeJSON(ctx context.Context, m *guarded) (bool, error) {
	req := &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText(`Reply with {"ok": true}.`, genai.RoleUser)},
		Config: &genai.GenerateContentConfig{ResponseSchema: &genai.Schema{
			Type: genai.TypeObject, Properties: map[string]*genai.Schema{"ok": {Type: genai.TypeBoolean}}, Required: []string{"ok"},
		}},
	}
	_, err := m.generate(ctx, req)
	return err == nil, err
}
