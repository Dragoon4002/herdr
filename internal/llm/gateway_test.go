package llm

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/snehendu098/herdr/internal/events"
)

type harness struct {
	server *llmServer
	ledger *fakeLedger
	events *eventLog
	gw     *Gateway
}

func newHarness(t *testing.T, conn Connection, replies ...func(w http.ResponseWriter)) *harness {
	t.Helper()
	h := &harness{server: newLLMServer(t, replies...), ledger: &fakeLedger{}, events: &eventLog{}}
	conn.BaseURL = h.server.URL
	if conn.Type == "" {
		conn.Type = TypeOpenAI
	}
	if conn.ID == 0 {
		conn.ID = 1
	}
	h.gw = New(fakeResolver{"analyst": {Conn: conn, Model: "m"}}, h.ledger, h.events.notify)
	return h
}

func (h *harness) model(t *testing.T) model.LLM {
	t.Helper()
	m, err := h.gw.Model(t.Context(), "analyst")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestUnboundRoleIsNotConfigured(t *testing.T) {
	gw := New(fakeResolver{}, &fakeLedger{}, (&eventLog{}).notify)
	if _, err := gw.Model(t.Context(), "pm"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v", err)
	}
}

func TestTextCompletionRecordsUsage(t *testing.T) {
	h := newHarness(t, Connection{}, openAIText("hello"))
	resp, err := generate(h.model(t), userText("hi"))
	if err != nil {
		t.Fatal(err)
	}
	if responseText(resp) != "hello" || resp.UsageMetadata.PromptTokenCount != 10 {
		t.Fatalf("resp %+v", resp)
	}
	if len(h.ledger.rows) != 1 || h.ledger.rows[0] != (usageRow{1, "analyst", 10, 5}) {
		t.Fatalf("usage %+v", h.ledger.rows)
	}
}

func TestToolCallRoundTrip(t *testing.T) {
	h := newHarness(t, Connection{}, jsonReply(200, `{"id":"x","object":"chat.completion","created":1,"model":"m",
		"choices":[{"index":0,"finish_reason":"tool_calls","message":{"role":"assistant","content":null,
		"tool_calls":[{"id":"c1","type":"function","function":{"name":"get_price","arguments":"{\"asset\":\"HBAR\"}"}}]}}],
		"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	req := userText("price?")
	req.Config = &genai.GenerateContentConfig{Tools: []*genai.Tool{{FunctionDeclarations: []*genai.FunctionDeclaration{{
		Name: "get_price", Description: "price",
		ParametersJsonSchema: map[string]any{"type": "object", "properties": map[string]any{"asset": map[string]any{"type": "string"}}},
	}}}}}
	resp, err := generate(h.model(t), req)
	if err != nil {
		t.Fatal(err)
	}
	call := resp.Content.Parts[0].FunctionCall
	if call == nil || call.ID != "c1" || call.Name != "get_price" || call.Args["asset"] != "HBAR" {
		t.Fatalf("call %+v", resp.Content.Parts[0])
	}
	tools := h.server.body(0)["tools"].([]any)
	if fn := tools[0].(map[string]any)["function"].(map[string]any); fn["name"] != "get_price" {
		t.Fatalf("tools %+v", tools)
	}
}

func TestToolResultsAreSentBack(t *testing.T) {
	h := newHarness(t, Connection{}, openAIText("HBAR is 0.09"))
	req := userText("price?")
	req.Contents = append(req.Contents,
		&genai.Content{Role: genai.RoleModel, Parts: []*genai.Part{{FunctionCall: &genai.FunctionCall{ID: "c1", Name: "get_price", Args: map[string]any{"asset": "HBAR"}}}}},
		&genai.Content{Role: genai.RoleUser, Parts: []*genai.Part{{FunctionResponse: &genai.FunctionResponse{ID: "c1", Name: "get_price", Response: map[string]any{"px": "0.09"}}}}},
	)
	if _, err := generate(h.model(t), req); err != nil {
		t.Fatal(err)
	}
	msgs := h.server.body(0)["messages"].([]any)
	tool := msgs[2].(map[string]any)
	if tool["role"] != "tool" || tool["tool_call_id"] != "c1" || !strings.Contains(tool["content"].(string), "0.09") {
		t.Fatalf("messages %+v", msgs)
	}
}

func TestBudgetExhaustedFailsClosedBeforeCalling(t *testing.T) {
	h := newHarness(t, Connection{DailyTokenBudget: 1000}, openAIText("never"))
	h.ledger.used = 990
	_, err := generate(h.model(t), userText("hi"))
	if !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("err = %v", err)
	}
	if h.server.calls() != 0 || !h.events.has(events.LLMBudgetExhausted) {
		t.Fatalf("calls=%d events=%v", h.server.calls(), h.events.types)
	}
}

func TestConcurrencyCapIsEnforced(t *testing.T) {
	h := newHarness(t, Connection{MaxConcurrency: 1}, openAIText("ok"))
	h.server.hold = make(chan struct{})
	m := h.model(t)
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { _, _ = generate(m, userText("hi")) })
	}
	for range 3 {
		h.server.hold <- struct{}{}
	}
	wg.Wait()
	if h.server.maxSeen != 1 {
		t.Fatalf("max in flight = %d", h.server.maxSeen)
	}
}

func TestRateLimitRetriesThenSucceeds(t *testing.T) {
	limited := jsonReply(429, `{"error":{"message":"slow down"}}`)
	h := newHarness(t, Connection{}, limited, limited, openAIText("ok"))
	if _, err := generate(h.model(t), userText("hi")); err != nil {
		t.Fatal(err)
	}
	if h.server.calls() != 3 {
		t.Fatalf("calls = %d", h.server.calls())
	}
}

func TestRateLimitGivesUpAfterThreeRetries(t *testing.T) {
	h := newHarness(t, Connection{}, jsonReply(429, `{"error":{"message":"slow down"}}`))
	_, err := generate(h.model(t), userText("hi"))
	if !errors.Is(err, ErrUnavailable) || h.server.calls() != 1+MAX_RETRIES {
		t.Fatalf("err=%v calls=%d", err, h.server.calls())
	}
	if !h.events.has(events.LLMUnavailable) {
		t.Fatal("want llm.unavailable event")
	}
}

func TestExtraParamsAreMerged(t *testing.T) {
	h := newHarness(t, Connection{ExtraParams: map[string]any{"reasoning_format": "hidden"}}, openAIText("ok"))
	if _, err := generate(h.model(t), userText("hi")); err != nil {
		t.Fatal(err)
	}
	if h.server.body(0)["reasoning_format"] != "hidden" {
		t.Fatalf("body %+v", h.server.body(0))
	}
}

func verdictRequest() *model.LLMRequest {
	req := userText("verdict?")
	req.Config = &genai.GenerateContentConfig{ResponseSchema: &genai.Schema{
		Type:       genai.TypeObject,
		Properties: map[string]*genai.Schema{"verdict": {Type: genai.TypeString, Enum: []string{"Buy", "Hold"}}},
		Required:   []string{"verdict"},
	}}
	return req
}

func TestStructuredOutputUsesStrictSchema(t *testing.T) {
	h := newHarness(t, Connection{}, openAIText(`{"verdict":"Buy"}`))
	resp, err := generate(h.model(t), verdictRequest())
	if err != nil || responseText(resp) != `{"verdict":"Buy"}` {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
	format := h.server.body(0)["response_format"].(map[string]any)
	if format["type"] != "json_schema" {
		t.Fatalf("format %+v", format)
	}
}

func TestStructuredOutputFallsBackToJSONMode(t *testing.T) {
	h := newHarness(t, Connection{}, jsonReply(400, `{"error":{"message":"response_format json_schema unsupported"}}`), openAIText(`{"verdict":"Hold"}`))
	if _, err := generate(h.model(t), verdictRequest()); err != nil {
		t.Fatal(err)
	}
	if h.server.body(1)["response_format"].(map[string]any)["type"] != "json_object" {
		t.Fatalf("second body %+v", h.server.body(1))
	}
}

func TestStructuredOutputRetriesOnceWithValidationError(t *testing.T) {
	h := newHarness(t, Connection{}, openAIText(`{"verdict":"Maybe"}`), openAIText(`{"verdict":"Hold"}`))
	resp, err := generate(h.model(t), verdictRequest())
	if err != nil || responseText(resp) != `{"verdict":"Hold"}` {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
	msgs := h.server.body(1)["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)
	if !strings.Contains(last["content"].(string), "invalid") {
		t.Fatalf("retry message %+v", last)
	}
}

func TestStructuredOutputFailsAfterOneRetry(t *testing.T) {
	h := newHarness(t, Connection{}, openAIText(`not json`))
	_, err := generate(h.model(t), verdictRequest())
	if !errors.Is(err, ErrInvalidOutput) || h.server.calls() != 2 {
		t.Fatalf("err=%v calls=%d", err, h.server.calls())
	}
}

func TestUnsetBudgetDefaultsAndUnlimitedIsExplicit(t *testing.T) {
	h := newHarness(t, Connection{}, openAIText("ok"))
	if _, err := generate(h.model(t), userText("hi")); err != nil {
		t.Fatal(err)
	}
	if h.ledger.budgets[0] != DEFAULT_DAILY_BUDGET {
		t.Fatalf("unset budget reserved against %d", h.ledger.budgets[0])
	}
	h = newHarness(t, Connection{Unlimited: true}, openAIText("ok"))
	h.ledger.used = 10 * DEFAULT_DAILY_BUDGET
	if _, err := generate(h.model(t), userText("hi")); err != nil || h.ledger.budgets[0] > 0 {
		t.Fatalf("unlimited err %v budget %d", err, h.ledger.budgets[0])
	}
}

func TestMissingUsageSettlesTheEstimate(t *testing.T) {
	h := newHarness(t, Connection{}, jsonReply(200, `{"id":"x","object":"chat.completion","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"ok"}}]}`))
	if _, err := generate(h.model(t), userText("hi")); err != nil {
		t.Fatal(err)
	}
	if r := h.ledger.rows[0]; r.in <= 0 || r.in != h.ledger.used {
		t.Fatalf("usage-less reply recorded %+v used %d", r, h.ledger.used)
	}
}

func TestLedgerWriteErrorFailsTheCall(t *testing.T) {
	h := newHarness(t, Connection{}, openAIText("ok"))
	h.ledger.settleErr = errors.New("db down")
	if _, err := generate(h.model(t), userText("hi")); err == nil {
		t.Fatal("call succeeded without recording usage")
	}
}

func TestGenericBadRequestDoesNotDowngradeStructuredOutput(t *testing.T) {
	h := newHarness(t, Connection{}, jsonReply(400, `{"error":{"message":"maximum context length exceeded"}}`), openAIText(`{"verdict":"Hold"}`))
	if _, err := generate(h.model(t), verdictRequest()); err == nil {
		t.Fatal("context-length 400 was retried in JSON mode")
	}
	if h.server.calls() != 1 {
		t.Fatalf("calls %d", h.server.calls())
	}
}

const groqFailedGeneration = `{"error":{"message":"Failed to validate JSON. Please adjust your prompt. See 'failed_generation' for more details.","type":"invalid_request_error","code":"json_validate_failed","failed_generation":"{\"signal\":"}}`

func TestFailedGenerationFallsBackToJSONMode(t *testing.T) {
	h := newHarness(t, Connection{}, jsonReply(400, groqFailedGeneration), openAIText(`{"verdict":"Hold"}`), openAIText(`{"verdict":"Buy"}`))
	for range 2 {
		if _, err := generate(h.model(t), verdictRequest()); err != nil {
			t.Fatal(err)
		}
	}
	if h.server.calls() != 3 || h.server.body(1)["response_format"].(map[string]any)["type"] != "json_object" {
		t.Fatalf("calls %d second body %+v", h.server.calls(), h.server.body(1))
	}
	if h.server.body(2)["response_format"].(map[string]any)["type"] != "json_object" {
		t.Fatalf("strict mode not remembered as failing: %+v", h.server.body(2))
	}
}

func TestProviderErrorMessageIsSurfaced(t *testing.T) {
	h := newHarness(t, Connection{}, jsonReply(400, groqFailedGeneration), jsonReply(400, groqFailedGeneration))
	_, err := generate(h.model(t), verdictRequest())
	if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "json_validate_failed: Failed to validate JSON") {
		t.Fatalf("err %v", err)
	}
}

func TestStrictDowngradeExpires(t *testing.T) {
	h := newHarness(t, Connection{}, jsonReply(400, `{"error":{"message":"json_schema unsupported"}}`), openAIText(`{"verdict":"Hold"}`), openAIText(`{"verdict":"Hold"}`))
	now := time.Now()
	h.gw.now = func() time.Time { return now }
	if _, err := generate(h.model(t), verdictRequest()); err != nil {
		t.Fatal(err)
	}
	now = now.Add(NON_STRICT_TTL + time.Minute)
	if _, err := generate(h.model(t), verdictRequest()); err != nil {
		t.Fatal(err)
	}
	if h.server.body(2)["response_format"].(map[string]any)["type"] != "json_schema" {
		t.Fatalf("strict mode not retried after ttl: %+v", h.server.body(2)["response_format"])
	}
}

const toolUseFailed = `{"error":{"code":"tool_use_failed","message":"tool call validation failed: attempted to call tool 'forecastOrd' which was not in request.tools"}}`

func TestHallucinatedToolCallIsRetried(t *testing.T) {
	h := newHarness(t, Connection{}, jsonReply(400, toolUseFailed), openAIText("ok"))
	resp, err := generate(h.model(t), userText("hi"))
	if err != nil || responseText(resp) != "ok" || h.server.calls() != 2 {
		t.Fatalf("resp=%v err=%v calls=%d", resp, err, h.server.calls())
	}
}

func TestHallucinatedToolCallGivesUpAfterTwoRetries(t *testing.T) {
	h := newHarness(t, Connection{}, jsonReply(400, toolUseFailed))
	_, err := generate(h.model(t), userText("hi"))
	if !errors.Is(err, ErrUnavailable) || h.server.calls() != 1+TOOL_USE_RETRIES {
		t.Fatalf("err=%v calls=%d", err, h.server.calls())
	}
}
