package orchestrator

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/tool"
)

const (
	TOOL_COMMITTEE = "committee_run"
	TOOL_ORDER     = "trade_prepare"
)

// The dashboard charts these tools' results, so their output rides along on the done event.
const TOOL_FORECAST = "forecast_run"

var ErrTurnBudget = errors.New("turn budget exceeded")

type TurnLimits struct {
	MaxToolCalls     int
	MaxCommitteeRuns int
	MaxTokens        int64
	WallClock        time.Duration
}

var DEFAULT_TURN_LIMITS = TurnLimits{MaxToolCalls: 15, MaxCommitteeRuns: 3, MaxTokens: 200_000, WallClock: 5 * time.Minute}

// turnGuard stops a chat turn that loops on tools, re-runs the committee, or overspends tokens/time.
type turnGuard struct {
	limits    TurnLimits
	deadline  time.Time
	mu        sync.Mutex
	toolCalls int
	committee int
	tokens    int64
	results   map[string]map[string]any
	// tripped carries a tool-side breach to the next model call, which is where ADK lets us abort the run.
	tripped error
}

func newTurnGuard(limits TurnLimits, now time.Time) *turnGuard {
	return &turnGuard{limits: limits, deadline: now.Add(limits.WallClock), results: map[string]map[string]any{}}
}

func (g *turnGuard) beforeTool(_ agent.ToolContext, t tool.Tool, args map[string]any) (map[string]any, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.toolCalls++
	if g.toolCalls > g.limits.MaxToolCalls {
		return g.trip(fmt.Errorf("%w: more than %d tool calls", ErrTurnBudget, g.limits.MaxToolCalls))
	}
	key := callKey(t.Name(), args)
	if prev, ok := g.results[key]; ok {
		return map[string]any{"deduplicated": true, "result": prev}, nil
	}
	if t.Name() == TOOL_COMMITTEE {
		g.committee++
		if g.committee > g.limits.MaxCommitteeRuns {
			return g.trip(fmt.Errorf("%w: more than %d committee runs", ErrTurnBudget, g.limits.MaxCommitteeRuns))
		}
	}
	return nil, nil
}

func (g *turnGuard) afterTool(_ agent.ToolContext, t tool.Tool, args, result map[string]any, err error) (map[string]any, error) {
	if err != nil {
		return nil, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	key := callKey(t.Name(), args)
	if _, ok := g.results[key]; !ok {
		g.results[key] = result
	}
	return nil, nil
}

func (g *turnGuard) beforeModel(_ agent.CallbackContext, _ *model.LLMRequest) (*model.LLMResponse, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.tripped != nil {
		return nil, g.tripped
	}
	if g.tokens >= g.limits.MaxTokens {
		return nil, fmt.Errorf("%w: %d tokens used", ErrTurnBudget, g.tokens)
	}
	if time.Now().After(g.deadline) {
		return nil, fmt.Errorf("%w: over %s", ErrTurnBudget, g.limits.WallClock)
	}
	return nil, nil
}

func (g *turnGuard) afterModel(_ agent.CallbackContext, resp *model.LLMResponse, _ error) (*model.LLMResponse, error) {
	if resp == nil || resp.UsageMetadata == nil {
		return nil, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.tokens += int64(resp.UsageMetadata.PromptTokenCount + resp.UsageMetadata.CandidatesTokenCount)
	return nil, nil
}

// addCommittee charges a nested committee run to this turn; cached results cost nothing.
func (g *turnGuard) addCommittee(o Outcome) {
	if o.Cached || o.Committee == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.tokens += o.Committee.Tokens
}

func (g *turnGuard) trip(err error) (map[string]any, error) {
	g.tripped = err
	return map[string]any{"error": err.Error()}, nil
}

func callKey(name string, args map[string]any) string {
	raw, _ := json.Marshal(args)
	return name + string(raw)
}
