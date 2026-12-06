package llm

import (
	"testing"

	"google.golang.org/genai"
)

const anthropicToolUse = `{"id":"m","type":"message","role":"assistant","model":"claude","stop_reason":"tool_use",
	"content":[{"type":"text","text":"checking"},{"type":"tool_use","id":"tu1","name":"get_price","input":{"asset":"HBAR"}}],
	"usage":{"input_tokens":7,"output_tokens":3}}`

func TestAnthropicToolUse(t *testing.T) {
	h := newHarness(t, Connection{Type: TypeAnthropic, APIKey: "k"}, jsonReply(200, anthropicToolUse))
	req := userText("price?")
	req.Config = &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromText("be brief", genai.RoleUser),
		Tools: []*genai.Tool{{FunctionDeclarations: []*genai.FunctionDeclaration{{Name: "get_price",
			ParametersJsonSchema: map[string]any{"type": "object", "properties": map[string]any{"asset": map[string]any{"type": "string"}}, "required": []string{"asset"}}}}}},
	}
	resp, err := generate(h.model(t), req)
	if err != nil {
		t.Fatal(err)
	}
	call := resp.Content.Parts[1].FunctionCall
	if responseText(resp) != "checking" || call.ID != "tu1" || call.Args["asset"] != "HBAR" {
		t.Fatalf("resp %+v", resp.Content.Parts)
	}
	body := h.server.body(0)
	if body["system"].([]any)[0].(map[string]any)["text"] != "be brief" || body["tools"] == nil {
		t.Fatalf("body %+v", body)
	}
	if h.ledger.rows[0].in != 7 || h.ledger.rows[0].out != 3 {
		t.Fatalf("usage %+v", h.ledger.rows)
	}
}

func TestAnthropicStructuredOutput(t *testing.T) {
	h := newHarness(t, Connection{Type: TypeAnthropic, APIKey: "k"}, jsonReply(200, `{"id":"m","type":"message","role":"assistant",
		"content":[{"type":"text","text":"{\"verdict\":\"Buy\"}"}],"usage":{"input_tokens":1,"output_tokens":1}}`))
	if _, err := generate(h.model(t), verdictRequest()); err != nil {
		t.Fatal(err)
	}
	format := h.server.body(0)["output_config"].(map[string]any)["format"].(map[string]any)
	if format["type"] != "json_schema" {
		t.Fatalf("format %+v", format)
	}
}
