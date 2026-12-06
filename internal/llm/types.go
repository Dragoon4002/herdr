package llm

import (
	"context"
	"errors"
	"time"

	"google.golang.org/adk/model"
)

const (
	TypeOpenAI    = "openai"
	TypeAnthropic = "anthropic"

	TLSVerify   = "verify"
	TLSCustomCA = "custom_ca"
	TLSSkip     = "skip"

	DEFAULT_ROLE       = "default"
	DEFAULT_MAX_TOKENS = 4096
	DEFAULT_TIMEOUT    = 120 * time.Second
	MAX_RETRIES        = 3
	CHARS_PER_TOKEN    = 4
	// DEFAULT_DAILY_BUDGET caps a connection with no budget set; only Unlimited lifts the cap.
	DEFAULT_DAILY_BUDGET = 200_000
)

var (
	ErrNotConfigured   = errors.New("llm: not configured")
	ErrBudgetExhausted = errors.New("llm: daily token budget exhausted")
	ErrUnavailable     = errors.New("llm: unavailable")
	ErrInvalidOutput   = errors.New("llm: structured output invalid")
)

type Connection struct {
	ID               int64             `json:"id"`
	Name             string            `json:"name"`
	Type             string            `json:"type"`
	BaseURL          string            `json:"base_url"`
	APIKey           string            `json:"-"`
	HasKey           bool              `json:"has_key"`
	Headers          map[string]string `json:"-"`
	ExtraParams      map[string]any    `json:"extra_params"`
	TLSMode          string            `json:"tls_mode"`
	CAPEM            string            `json:"ca_pem,omitempty"`
	Timeout          time.Duration     `json:"-"`
	MaxConcurrency   int               `json:"max_concurrency"`
	DailyTokenBudget int64             `json:"daily_token_budget,omitempty"`
	Unlimited        bool              `json:"unlimited"`
}

// Budget is the enforced daily cap; zero means the user explicitly chose unlimited.
func (c Connection) Budget() int64 {
	switch {
	case c.Unlimited:
		return 0
	case c.DailyTokenBudget > 0:
		return c.DailyTokenBudget
	}
	return DEFAULT_DAILY_BUDGET
}

type Binding struct {
	Conn  Connection
	Model string
}

type Resolver interface {
	Resolve(ctx context.Context, role string) (Binding, error)
}

// Ledger books an estimate before a call and settles actual usage after, so concurrent calls cannot overspend.
type Ledger interface {
	Reserve(ctx context.Context, connectionID int64, role string, estimate, budget int64) error
	Settle(ctx context.Context, connectionID int64, role string, estimate, input, output int64) error
}

type Notifier func(ctx context.Context, eventType string, payload map[string]any)

// provider is one wire protocol; strict selects native schema enforcement over JSON mode.
type provider interface {
	complete(ctx context.Context, req *model.LLMRequest, strict bool) (*model.LLMResponse, error)
}
