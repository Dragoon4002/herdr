package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/adk/model"

	"github.com/snehendu098/herdr/internal/llm"
	"github.com/snehendu098/herdr/internal/llm/llmtest"
)

type api struct {
	t      *testing.T
	url    string
	server *Server
}

func newAPI(t *testing.T) *api {
	t.Helper()
	store, pool := setupDB(t)
	llmStore := llm.NewStore(pool, llm.NewPassphraseCipher("pw"))
	gw := llm.New(llmStore, llmStore, func(context.Context, string, map[string]any) {})
	sessions := NewSessions(pool)
	runner := &fakeRunner{verdict: "Buy"}
	s := &Server{
		Store: store, LLM: llmStore, Gateway: gw, Sessions: sessions, Market: newFakeMarket(),
		Waker:    NewWaker(runner, store, func(context.Context) bool { return false }),
		Forecast: NewForecastRouter(pool, llm.NewPassphraseCipher("pw"), "http://forecast.invalid", ""),
		Chat: &Chat{
			Model:    func(ctx context.Context) (model.LLM, error) { return gw.Model(ctx, "chat") },
			Pipeline: runner, Sessions: sessions,
		},
	}
	mux := http.NewServeMux()
	s.Register(mux)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return &api{t: t, url: ts.URL, server: s}
}

func (a *api) do(method, path, token string, body any) (int, map[string]any, string) {
	a.t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, a.url+path, bytes.NewReader(raw))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(res.Body)
	var out map[string]any
	_ = json.Unmarshal(text, &out)
	return res.StatusCode, out, string(text)
}

func errorCode(out map[string]any) string {
	e, _ := out["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func TestChatWithoutLLMReturns409(t *testing.T) {
	a := newAPI(t)
	status, out, _ := a.do("POST", "/chat", "", map[string]any{"message": "hi"})
	if status != http.StatusConflict || errorCode(out) != "llm_not_configured" {
		t.Fatalf("status %d out %v", status, out)
	}
}

func TestChatStreamsSSE(t *testing.T) {
	a := newAPI(t)
	scripted := llmtest.New("", llmtest.ToolCall("c", TOOL_COMMITTEE, map[string]any{"asset": "HBAR"}), llmtest.Text("Buy at 0.09"))
	a.server.Chat.Model = func(context.Context) (model.LLM, error) { return scripted, nil }
	status, _, body := a.do("POST", "/chat", "", map[string]any{"message": "how is HBAR?"})
	for _, want := range []string{"event: tool_call", "event: verdict", "event: token", "event: done", `"session_id":"1"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("status %d body missing %q:\n%s", status, want, body)
		}
	}
	status, out, _ := a.do("GET", "/sessions/1/messages", "", nil)
	if msgs, _ := out["messages"].([]any); status != 200 || len(msgs) < 3 {
		t.Fatalf("messages status %d %v", status, out)
	}
}

func TestLLMConnectionsNeverLeakKeys(t *testing.T) {
	a := newAPI(t)
	status, out, _ := a.do("POST", "/llm/connections", "", map[string]any{"name": "groq", "type": "openai", "base_url": "https://x/v1", "api_key": "gsk_secret"})
	if status != http.StatusCreated {
		t.Fatalf("create %d %v", status, out)
	}
	id := out["id"]
	if status, _, _ := a.do("POST", "/llm/roles", "", map[string]any{"role": "default", "connection_id": id, "model": "qwen"}); status != 200 {
		t.Fatalf("role %d", status)
	}
	_, _, body := a.do("GET", "/llm/connections", "", nil)
	if strings.Contains(body, "gsk_secret") || !strings.Contains(body, "groq") {
		t.Fatalf("list body %s", body)
	}
	status, out, _ = a.do("GET", "/llm/usage?day=2026-12-06", "", nil)
	if status != 200 || out["rows"] == nil {
		t.Fatalf("usage %d %v", status, out)
	}
}

func TestAgentTokensAndHumanOnlyRoutes(t *testing.T) {
	a := newAPI(t)
	status, out, _ := a.do("POST", "/agent-tokens", "", map[string]any{"name": "laptop", "client": "claude-code", "scopes": []string{"read"}})
	if status != http.StatusCreated {
		t.Fatalf("create token %d %v", status, out)
	}
	token := out["token"].(string)
	if status, out, _ := a.do("GET", "/llm/connections", token, nil); status != http.StatusForbidden || errorCode(out) != "human_only" {
		t.Fatalf("agent reached human-only route: %d %v", status, out)
	}
	if status, _, _ := a.do("GET", "/decisions", token, nil); status != 200 {
		t.Fatalf("agent blocked from decisions: %d", status)
	}
	if status, _, _ := a.do("GET", "/decisions", "hdr_bogus", nil); status != http.StatusUnauthorized {
		t.Fatalf("bogus token status %d", status)
	}
	id := out["agent_token"].(map[string]any)["id"].(float64)
	if status, _, _ := a.do("DELETE", "/agent-tokens/"+jsonNum(id), "", nil); status != 200 {
		t.Fatalf("revoke %d", status)
	}
	if status, _, _ := a.do("GET", "/decisions", token, nil); status != http.StatusUnauthorized {
		t.Fatalf("revoked token still works: %d", status)
	}
}

func TestTriggerUnknownEventIs404AndInboxAck(t *testing.T) {
	a := newAPI(t)
	if status, _, _ := a.do("POST", "/trigger", "", map[string]any{"event_id": 999}); status != http.StatusNotFound {
		t.Fatalf("trigger status %d", status)
	}
	if status, out, _ := a.do("GET", "/inbox", "", nil); status != 200 || len(out["items"].([]any)) != 0 {
		t.Fatalf("inbox %d %v", status, out)
	}
	if status, _, _ := a.do("POST", "/inbox/5/ack", "", nil); status != http.StatusNotFound {
		t.Fatalf("ack missing status %d", status)
	}
}

func TestForecastSettingsEndpoints(t *testing.T) {
	a := newAPI(t)
	status, out, _ := a.do("GET", "/forecast/settings", "", nil)
	if status != 200 || out["backend"] != BackendBuiltinCPU || out["paths"] != float64(30) {
		t.Fatalf("get %d %v", status, out)
	}
	status, out, body := a.do("PUT", "/forecast/settings", "", map[string]any{"backend": "off", "token": "secret-token"})
	if status != 200 || out["token_set"] != true || strings.Contains(body, "secret-token") {
		t.Fatalf("put %d %s", status, body)
	}
	if status, out, _ := a.do("PUT", "/forecast/settings", "", map[string]any{"backend": "warp"}); status != 400 || errorCode(out) != "invalid_settings" {
		t.Fatalf("invalid put %d %v", status, out)
	}
}

func jsonNum(f float64) string {
	raw, _ := json.Marshal(f)
	return string(raw)
}
