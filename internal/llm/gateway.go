package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/openai/openai-go/v3"
	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/snehendu098/herdr/internal/events"
)

const (
	RETRY_FEEDBACK = "Your previous reply was invalid: %v. Reply again with only a JSON object that matches the schema."
	// NON_STRICT_TTL re-probes native schema support daily, since providers add it over time.
	NON_STRICT_TTL = 24 * time.Hour
	// TOOL_USE_RETRIES resamples when the model invents a tool name; a fresh sample usually picks a real one.
	TOOL_USE_RETRIES = 2
)

// SCHEMA_ERROR_HINTS mark a 400 as "structured output unsupported" rather than a bad prompt.
var SCHEMA_ERROR_HINTS = []string{"response_format", "json_schema", "schema", "output_config", "structured"}

type Gateway struct {
	resolver  Resolver
	ledger    Ledger
	notify    Notifier
	mu        sync.Mutex
	sems      map[string]chan struct{}
	nonStrict sync.Map
	now       func() time.Time
}

func New(resolver Resolver, ledger Ledger, notify Notifier) *Gateway {
	return &Gateway{resolver: resolver, ledger: ledger, notify: notify, sems: map[string]chan struct{}{}, now: time.Now}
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
	estimate := estimateTokens(req)
	if err := m.reserve(ctx, estimate); err != nil {
		return nil, err
	}
	release, err := m.gw.acquire(ctx, m.binding.Conn)
	if err != nil {
		return nil, errors.Join(err, m.settle(ctx, estimate, 0, 0))
	}
	defer release()
	resp, err := m.complete(ctx, req)
	if err != nil {
		return nil, errors.Join(m.unavailable(ctx, err), m.settle(ctx, estimate, 0, 0))
	}
	in, out := estimate, int64(0)
	if u := resp.UsageMetadata; u != nil {
		in, out = int64(u.PromptTokenCount), int64(u.CandidatesTokenCount)
	}
	if err := m.settle(ctx, estimate, in, out); err != nil {
		return nil, err
	}
	return resp, nil
}

// complete tries native schema enforcement once per connection+model, then sticks to JSON mode.
func (m *guarded) complete(ctx context.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
	key := fmt.Sprintf("%d/%s", m.binding.Conn.ID, m.binding.Model)
	strict := responseSchema(req) != nil && !m.gw.knownNonStrict(key)
	resp, err := m.sample(ctx, req, strict)
	switch {
	case strict && (isSchemaRejection(err) || isGenerationFailure(err)):
		m.gw.nonStrict.Store(key, m.gw.now())
		return m.sample(ctx, req, false)
	case isGenerationFailure(err):
		return m.sample(ctx, req, false)
	}
	return resp, err
}

func (m *guarded) sample(ctx context.Context, req *model.LLMRequest, strict bool) (*model.LLMResponse, error) {
	resp, err := m.provider.complete(ctx, req, strict)
	for range TOOL_USE_RETRIES {
		if !isToolUseFailure(err) {
			break
		}
		resp, err = m.provider.complete(ctx, req, strict)
	}
	return resp, err
}

// Groq 400s when the model calls a tool absent from request.tools.
func isToolUseFailure(err error) bool {
	code, body := apiError(err)
	return code == http.StatusBadRequest && strings.Contains(body, "tool_use_failed")
}

// Groq 400s a sampled answer that missed the format; JSON mode plus our own schema check is more forgiving.
func isGenerationFailure(err error) bool {
	code, body := apiError(err)
	return code == http.StatusBadRequest && (strings.Contains(body, "json_validate_failed") || strings.Contains(body, "failed_generation"))
}

func (g *Gateway) knownNonStrict(key string) bool {
	since, ok := g.nonStrict.Load(key)
	return ok && g.now().Sub(since.(time.Time)) < NON_STRICT_TTL
}

func (m *guarded) reserve(ctx context.Context, estimate int64) error {
	budget := m.binding.Conn.Budget()
	err := m.gw.ledger.Reserve(ctx, m.binding.Conn.ID, m.role, estimate, budget)
	if errors.Is(err, ErrBudgetExhausted) {
		m.gw.notify(ctx, events.LLMBudgetExhausted, m.payload(map[string]any{"budget": budget}))
		return err
	}
	if err != nil {
		return fmt.Errorf("llm: reserve budget: %w", err)
	}
	return nil
}

// settle failing fails the call: unbooked spend would silently lift the budget.
func (m *guarded) settle(ctx context.Context, estimate, in, out int64) error {
	if err := m.gw.ledger.Settle(context.WithoutCancel(ctx), m.binding.Conn.ID, m.role, estimate, in, out); err != nil {
		return fmt.Errorf("llm: record usage: %w", err)
	}
	return nil
}

func (m *guarded) unavailable(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	if detail := providerMessage(err); detail != "" {
		err = fmt.Errorf("%w: %s", err, detail)
	}
	m.gw.notify(ctx, events.LLMUnavailable, m.payload(map[string]any{"error": err.Error()}))
	return fmt.Errorf("%w: %v", ErrUnavailable, err)
}

// The SDK's error string drops the body, which is the only place the provider says what went wrong.
func providerMessage(err error) string {
	_, dump := apiError(err)
	_, body, _ := strings.Cut(dump, "\r\n\r\n")
	var parsed struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if json.Unmarshal([]byte(body), &parsed) != nil || parsed.Error.Message == "" {
		return ""
	}
	return strings.TrimPrefix(parsed.Error.Code+": "+parsed.Error.Message, ": ")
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

func isSchemaRejection(err error) bool {
	code, body := apiError(err)
	if code != http.StatusBadRequest && code != http.StatusUnprocessableEntity {
		return false
	}
	body = strings.ToLower(body)
	return slices.ContainsFunc(SCHEMA_ERROR_HINTS, func(hint string) bool { return strings.Contains(body, hint) })
}

// apiError returns the provider's status and response body; the SDK error strings omit the body.
func apiError(err error) (int, string) {
	var oe *openai.Error
	if errors.As(err, &oe) {
		return oe.StatusCode, string(oe.DumpResponse(true))
	}
	var ae *anthropic.Error
	if errors.As(err, &ae) {
		return ae.StatusCode, string(ae.DumpResponse(true))
	}
	return 0, ""
}
