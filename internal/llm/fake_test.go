package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

type fakeResolver map[string]Binding

func (f fakeResolver) Resolve(_ context.Context, role string) (Binding, error) {
	b, ok := f[role]
	if !ok {
		return Binding{}, ErrNotConfigured
	}
	return b, nil
}

type usageRow struct {
	conn    int64
	role    string
	in, out int64
}

type fakeLedger struct {
	mu        sync.Mutex
	used      int64
	budgets   []int64
	rows      []usageRow
	settleErr error
}

func (l *fakeLedger) Reserve(_ context.Context, _ int64, _ string, est, budget int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.budgets = append(l.budgets, budget)
	if budget > 0 && l.used+est > budget {
		return ErrBudgetExhausted
	}
	l.used += est
	return nil
}

func (l *fakeLedger) Settle(_ context.Context, conn int64, role string, est, in, out int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.settleErr != nil {
		return l.settleErr
	}
	l.used += in + out - est
	l.rows = append(l.rows, usageRow{conn, role, in, out})
	return nil
}

type eventLog struct {
	mu    sync.Mutex
	types []string
}

func (e *eventLog) notify(_ context.Context, eventType string, _ map[string]any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.types = append(e.types, eventType)
}

func (e *eventLog) has(eventType string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, t := range e.types {
		if t == eventType {
			return true
		}
	}
	return false
}

// llmServer records every request body and answers with the next scripted reply.
type llmServer struct {
	*httptest.Server
	mu       sync.Mutex
	bodies   []map[string]any
	replies  []func(http.ResponseWriter)
	inFlight int
	maxSeen  int
	hold     chan struct{}
}

func newLLMServer(t *testing.T, replies ...func(http.ResponseWriter)) *llmServer {
	s := &llmServer{replies: replies}
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.Close)
	return s
}

func (s *llmServer) handle(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	s.mu.Lock()
	s.bodies = append(s.bodies, body)
	s.inFlight++
	s.maxSeen = max(s.maxSeen, s.inFlight)
	reply := s.replies[min(len(s.bodies), len(s.replies))-1]
	hold := s.hold
	s.mu.Unlock()
	if hold != nil {
		<-hold
	}
	reply(w)
	s.mu.Lock()
	s.inFlight--
	s.mu.Unlock()
}

func (s *llmServer) calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.bodies)
}

func (s *llmServer) body(i int) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bodies[i]
}

func jsonReply(status int, body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("content-type", "application/json")
		w.Header().Set("retry-after-ms", "1")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func openAIText(text string) func(http.ResponseWriter) {
	msg, _ := json.Marshal(text)
	return jsonReply(200, `{"id":"x","object":"chat.completion","created":1,"model":"m",
		"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":`+string(msg)+`}}],
		"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`)
}

func generate(m model.LLM, req *model.LLMRequest) (*model.LLMResponse, error) {
	var last *model.LLMResponse
	for resp, err := range m.GenerateContent(context.Background(), req, false) {
		if err != nil {
			return nil, err
		}
		last = resp
	}
	return last, nil
}

func userText(text string) *model.LLMRequest {
	return &model.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText(text, genai.RoleUser)}}
}

func responseText(resp *model.LLMResponse) string {
	var out string
	for _, p := range resp.Content.Parts {
		out += p.Text
	}
	return out
}
