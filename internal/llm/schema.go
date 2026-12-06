package llm

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

const JSON_MODE_INSTRUCTION = "Reply with only a JSON object (no prose, no code fences) that matches this JSON Schema:\n"

func responseSchema(req *model.LLMRequest) *genai.Schema {
	if req.Config == nil {
		return nil
	}
	return req.Config.ResponseSchema
}

func schemaJSON(s *genai.Schema) map[string]any {
	out := map[string]any{}
	if s.Type != "" {
		out["type"] = strings.ToLower(string(s.Type))
	}
	if s.Description != "" {
		out["description"] = s.Description
	}
	if len(s.Enum) > 0 {
		out["enum"] = s.Enum
	}
	if s.Items != nil {
		out["items"] = schemaJSON(s.Items)
	}
	addBounds(out, s)
	addProperties(out, s)
	return out
}

func addBounds(out map[string]any, s *genai.Schema) {
	if s.Minimum != nil {
		out["minimum"] = *s.Minimum
	}
	if s.Maximum != nil {
		out["maximum"] = *s.Maximum
	}
}

func addProperties(out map[string]any, s *genai.Schema) {
	// Property-less objects stay free-form (e.g. indicator maps); closing them would force {}.
	if s.Type != genai.TypeObject || len(s.Properties) == 0 {
		return
	}
	props := map[string]any{}
	for name, prop := range s.Properties {
		props[name] = schemaJSON(prop)
	}
	out["properties"] = props
	out["additionalProperties"] = false
	if len(s.Required) > 0 {
		out["required"] = s.Required
	}
}

func toJSONMap(v any) map[string]any {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

func declarations(req *model.LLMRequest) []*genai.FunctionDeclaration {
	if req.Config == nil {
		return nil
	}
	var out []*genai.FunctionDeclaration
	for _, t := range req.Config.Tools {
		if t != nil {
			out = append(out, t.FunctionDeclarations...)
		}
	}
	return out
}

func parameters(decl *genai.FunctionDeclaration) map[string]any {
	switch {
	case decl.ParametersJsonSchema != nil:
		return toJSONMap(decl.ParametersJsonSchema)
	case decl.Parameters != nil:
		return schemaJSON(decl.Parameters)
	}
	return map[string]any{"type": "object", "properties": map[string]any{}}
}

func systemText(req *model.LLMRequest) string {
	if req.Config == nil || req.Config.SystemInstruction == nil {
		return ""
	}
	return partsText(req.Config.SystemInstruction.Parts)
}

func jsonModeInstruction(schema *genai.Schema) string {
	raw, _ := json.Marshal(schemaJSON(schema))
	return JSON_MODE_INSTRUCTION + string(raw)
}

func partsText(parts []*genai.Part) string {
	var b strings.Builder
	for _, p := range parts {
		if p != nil && !p.Thought {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// conform strips reasoning/fences around the JSON and validates it against the schema.
func conform(resp *model.LLMResponse, schema *genai.Schema) (*model.LLMResponse, error) {
	text := extractJSON(partsText(resp.Content.Parts))
	var instance any
	if err := json.Unmarshal([]byte(text), &instance); err != nil {
		return nil, fmt.Errorf("%w: not JSON: %v", ErrInvalidOutput, err)
	}
	if err := validateInstance(instance, schema); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidOutput, err)
	}
	clean := *resp
	clean.Content = genai.NewContentFromText(text, genai.RoleModel)
	return &clean, nil
}

func validateInstance(instance any, schema *genai.Schema) error {
	raw, err := json.Marshal(schemaJSON(schema))
	if err != nil {
		return err
	}
	var js jsonschema.Schema
	if err := json.Unmarshal(raw, &js); err != nil {
		return err
	}
	resolved, err := js.Resolve(nil)
	if err != nil {
		return err
	}
	return resolved.Validate(instance)
}

func extractJSON(text string) string {
	if i := strings.LastIndex(text, "</think>"); i >= 0 {
		text = text[i+len("</think>"):]
	}
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end < start {
		return strings.TrimSpace(text)
	}
	return text[start : end+1]
}
