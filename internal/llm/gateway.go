package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"net/http"
	"sync"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/openai/openai-go/v3"
	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/snehendu098/herdr/internal/events"
)

const RETRY_FEEDBACK = "Your previous reply was invalid: %v. Reply again with only a JSON object that matches the schema."

type Gateway struct {
	resolver  Resolver
	ledger    Ledger
	notify    Notifier
	mu        sync.Mutex
	sems      map[string]chan struct{}
	nonStrict sync.Map
}

func New(resolver Resolver, ledger Ledger, notify Notifier) *Gateway {
	return &Gateway{resolver: resolver, ledger: ledger, notify: notify, sems: map[string]chan struct{}{}}
}

// Model binds a role to its connection; unbound roles fall back to the default role.
func (g *Gateway) Model(ctx context.Context, role string) (model.LLM, error) {
	b, err := g.resolver.Resolve(ctx, role)
	if errors.Is(err, ErrNotConfigured) && role != DEFAULT_ROLE {
		b, err = g.resolver.Resolve(ctx, DEFAULT_ROLE)
	}
	if err != nil {
		return nil, err
	}
	p, err := newProvider(b)
	if err != nil {
		return nil, err
	}
	return &guarded{gw: g, binding: b, role: role, provider: p}, nil
}

func newProvider(b Binding) (provider, error) {
	client, err := httpClient(b.Conn)
	if err != nil {
		return nil, err
	}
	switch b.Conn.Type {
	case TypeOpenAI:
		return newOpenAI(b, client), nil
	case TypeAnthropic:
		return newAnthropic(b, client), nil
	}
	return nil, fmt.Errorf("llm: unknown connection type %q", b.Conn.Type)
}

func (g *Gateway) acquire(ctx context.Context, conn Connection) (func(), error) {
	sem := g.semaphore(conn)
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (g *Gateway) semaphore(conn Connection) chan struct{} {
	key := fmt.Sprintf("%d/%d", conn.ID, conn.MaxConcurrency)
	g.mu.Lock()
	defer g.mu.Unlock()
	if sem, ok := g.sems[key]; ok {
		return sem
	}
	sem := make(chan struct{}, max(conn.MaxConcurrency, 1))
	g.sems[key] = sem
	return sem
}

type guarded struct {
	gw       *Gateway
	binding  Binding
	role     string
	provider provider
}

func (m *guarded) Name() string { return m.binding.Model }

func (m *guarded) GenerateContent(ctx context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		yield(m.generate(ctx, req))
	}
}

func (m *guarded) generate(ctx context.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
	schema := responseSchema(req)
	if schema == nil {
		return m.call(ctx, req)
	}
	resp, err := m.call(ctx, req)
	if err != nil {
		return nil, err
	}
	valid, invalid := conform(resp, schema)
	if invalid == nil {
		return valid, nil
	}
	resp, err = m.call(ctx, withFeedback(req, resp, invalid))
	if err != nil {
		return nil, err
	}
	return conform(resp, schema)
}

func (m *guarded) call(ctx context.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
	if err := m.checkBudget(ctx, req); err != nil {
		return nil, err
	}
	release, err := m.gw.acquire(ctx, m.binding.Conn)
	if err != nil {
		return nil, err
	}
	defer release()
	resp, err := m.complete(ctx, req)
	if err != nil {
		return nil, m.unavailable(ctx, err)
	}
	m.record(ctx, resp)
	return resp, nil
}

// complete tries native schema enforcement once per connection+model, then sticks to JSON mode.
func (m *guarded) complete(ctx context.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
	key := fmt.Sprintf("%d/%s", m.binding.Conn.ID, m.binding.Model)
	_, known := m.gw.nonStrict.Load(key)
	strict := responseSchema(req) != nil && !known
	resp, err := m.provider.complete(ctx, req, strict)
	if strict && isBadRequest(err) {
		m.gw.nonStrict.Store(key, true)
		return m.provider.complete(ctx, req, false)
	}
	return resp, err
}

func (m *guarded) checkBudget(ctx context.Context, req *model.LLMRequest) error {
	budget := m.binding.Conn.DailyTokenBudget
	if budget <= 0 {
		return nil
	}
	used, err := m.gw.ledger.UsedToday(ctx, m.binding.Conn.ID)
	if err != nil {
		return fmt.Errorf("llm: budget check: %w", err)
	}
	if used+estimateTokens(req) <= budget {
		return nil
	}
	m.gw.notify(ctx, events.LLMBudgetExhausted, m.payload(map[string]any{"used": used, "budget": budget}))
	return ErrBudgetExhausted
}

func (m *guarded) unavailable(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	m.gw.notify(ctx, events.LLMUnavailable, m.payload(map[string]any{"error": err.Error()}))
	return fmt.Errorf("%w: %v", ErrUnavailable, err)
}

func (m *guarded) record(ctx context.Context, resp *model.LLMResponse) {
	if resp.UsageMetadata == nil {
		return
	}
	in, out := int64(resp.UsageMetadata.PromptTokenCount), int64(resp.UsageMetadata.CandidatesTokenCount)
	if err := m.gw.ledger.Record(ctx, m.binding.Conn.ID, m.role, in, out); err != nil {
		slog.Warn("llm: record usage", "err", err)
	}
}

func (m *guarded) payload(extra map[string]any) map[string]any {
	extra["connection"] = m.binding.Conn.Name
	extra["connection_id"] = m.binding.Conn.ID
	extra["role"] = m.role
	extra["model"] = m.binding.Model
	return extra
}

func estimateTokens(req *model.LLMRequest) int64 {
	raw, _ := json.Marshal(req.Contents)
	cfg, _ := json.Marshal(req.Config)
	return int64((len(raw)+len(cfg))/CHARS_PER_TOKEN) + maxTokens(req)
}

func maxTokens(req *model.LLMRequest) int64 {
	if req.Config != nil && req.Config.MaxOutputTokens > 0 {
		return int64(req.Config.MaxOutputTokens)
	}
	return DEFAULT_MAX_TOKENS
}

func withFeedback(req *model.LLMRequest, resp *model.LLMResponse, cause error) *model.LLMRequest {
	retry := *req
	retry.Contents = append(append([]*genai.Content{}, req.Contents...),
		resp.Content,
		genai.NewContentFromText(fmt.Sprintf(RETRY_FEEDBACK, cause), genai.RoleUser))
	return &retry
}

func isBadRequest(err error) bool {
	code := statusCode(err)
	return code == http.StatusBadRequest || code == http.StatusUnprocessableEntity
}

func statusCode(err error) int {
	var oe *openai.Error
	if errors.As(err, &oe) {
		return oe.StatusCode
	}
	var ae *anthropic.Error
	if errors.As(err, &ae) {
		return ae.StatusCode
	}
	return 0
}
