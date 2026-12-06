package orchestrator

import (
	"cmp"
	"context"
	"errors"
	"time"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/adk/tool"
	"google.golang.org/genai"

	"github.com/snehendu098/herdr/internal/llm"
	"github.com/snehendu098/herdr/internal/orchestrator/prompts"
	"github.com/snehendu098/herdr/internal/orchestrator/tools"
)

const (
	EventToken    = "token"
	EventToolCall = "tool_call"
	EventVerdict  = "verdict"
	EventProposal = "proposal"
	EventDone     = "done"
	EventError    = "error"

	TOOL_RUNNING = "running"
	TOOL_DONE    = "done"
	TOOL_ERROR   = "error"

	CHAT_AGENT  = "herdr"
	SOURCE_USER = "user"
)

type ChatEvent struct {
	Type string
	Data any
}

type Chat struct {
	Model    func(ctx context.Context) (model.LLM, error)
	Tools    []tool.Tool
	Pipeline Runner
	Compile  func(ctx context.Context, text string) (CompileResult, error)
	Order    func(ctx context.Context, o ManualOrder) (Outcome, error)
	Memory   MemoryProvider
	Sessions session.Service
	Limits   TurnLimits
}

type committeeArgs struct {
	Asset string `json:"asset" jsonschema:"asset symbol, e.g. HBAR or NVDA"`
	Kind  string `json:"kind,omitempty" jsonschema:"crypto (default) or stock"`
}

type compileArgs struct {
	Text string `json:"text" jsonschema:"the strategy in the user's words"`
}

// Turn runs one user message through the ADK chat agent; emit receives SSE-ready events.
func (c *Chat) Turn(ctx context.Context, sessionID, message string, emit func(ChatEvent)) error {
	m, err := c.Model(ctx)
	if err != nil {
		return err
	}
	if sessionID, err = c.ensureSession(ctx, sessionID); err != nil {
		return err
	}
	limits := c.limits()
	ctx, cancel := context.WithTimeout(ctx, max(limits.WallClock, 0))
	defer cancel()
	r, err := c.runner(m, newTurnGuard(limits, time.Now()))
	if err != nil {
		return err
	}
	stream(ctx, r, sessionID, message, emit)
	return nil
}

func (c *Chat) limits() TurnLimits {
	if c.Limits == (TurnLimits{}) {
		return DEFAULT_TURN_LIMITS
	}
	return c.Limits
}

func stream(ctx context.Context, r *runner.Runner, sessionID, message string, emit func(ChatEvent)) {
	for ev, err := range r.Run(ctx, CHAT_USER, sessionID, genai.NewContentFromText(message, genai.RoleUser), agent.RunConfig{}) {
		if err != nil {
			emit(ChatEvent{Type: EventError, Data: errorPayload(err)})
			break
		}
		translate(ev, emit)
	}
	emit(ChatEvent{Type: EventDone, Data: map[string]any{"session_id": sessionID}})
}

func (c *Chat) ensureSession(ctx context.Context, sessionID string) (string, error) {
	if sessionID != "" {
		_, err := c.Sessions.Get(ctx, &session.GetRequest{AppName: CHAT_APP, UserID: CHAT_USER, SessionID: sessionID})
		return sessionID, err
	}
	created, err := c.Sessions.Create(ctx, &session.CreateRequest{AppName: CHAT_APP, UserID: CHAT_USER})
	if err != nil {
		return "", err
	}
	return created.Session.ID(), nil
}

func (c *Chat) runner(m model.LLM, guard *turnGuard) (*runner.Runner, error) {
	a, err := llmagent.New(llmagent.Config{
		Name: CHAT_AGENT, Model: m, InstructionProvider: c.instruction, Tools: c.tools(guard),
		BeforeToolCallbacks:  []llmagent.BeforeToolCallback{guard.beforeTool},
		AfterToolCallbacks:   []llmagent.AfterToolCallback{guard.afterTool},
		BeforeModelCallbacks: []llmagent.BeforeModelCallback{guard.beforeModel},
		AfterModelCallbacks:  []llmagent.AfterModelCallback{guard.afterModel},
	})
	if err != nil {
		return nil, err
	}
	return runner.New(runner.Config{AppName: CHAT_APP, Agent: a, SessionService: c.Sessions})
}

// instruction is rebuilt each request so profile edits apply immediately.
func (c *Chat) instruction(ctx agent.ReadonlyContext) (string, error) {
	base := prompts.Get("chat")
	if c.Memory == nil {
		return base, nil
	}
	return base + "\n\nUser profile (goals, risk appetite, preferences):\n" + c.Memory.Profile(ctx), nil
}

func (c *Chat) tools(guard *turnGuard) []tool.Tool {
	out := append([]tool.Tool{}, c.Tools...)
	out = append(out, tools.New(TOOL_COMMITTEE, "Run the full committee (snapshot, Kronos, analysts, debate, risk team, PM). act=true sends the verdict to the risk gate.",
		func(ctx context.Context, a committeeArgs) (any, error) {
			out, err := c.Pipeline.Run(ctx, Request{Asset: a.Asset, Kind: a.Kind, Source: SOURCE_USER, SkipFilter: true})
			if err != nil {
				return nil, err
			}
			guard.addCommittee(out)
			return committeeReply(out), nil
		}))
	if c.Order != nil {
		out = append(out, tools.New(TOOL_ORDER, "Prepare the manager's explicit buy/sell order (no committee). Returns an order card; nothing trades until the user clicks Execute and the risk gate passes it.",
			func(ctx context.Context, o ManualOrder) (any, error) {
				out, err := c.Order(ctx, o)
				if err != nil {
					return nil, err
				}
				return orderReply(out), nil
			}))
	}
	if c.Compile != nil {
		out = append(out, tools.New("strategy_compile", "Compile a plain-English strategy into a validated spec (no code).",
			func(ctx context.Context, a compileArgs) (any, error) { return c.Compile(ctx, a.Text) }))
	}
	return out
}

func committeeReply(o Outcome) map[string]any {
	reply := map[string]any{"card": verdictCard(o), "skipped": o.Skipped, "cached": o.Cached, "mode": orDefault(o.Mode, "unknown")}
	if o.Proposal != nil {
		reply["proposal"] = o.Proposal
	}
	return reply
}

func orderReply(o Outcome) map[string]any {
	card := verdictCard(o)
	card["manual"], card["size_usd"], card["rationale"] = true, o.Verdict.SizeUSD, o.Verdict.Rationale
	if o.Note != "" {
		card["note"] = o.Note
	}
	return map[string]any{"card": card, "mode": orDefault(o.Mode, "unknown")}
}

func verdictCard(o Outcome) map[string]any {
	stop := o.Verdict.Stop
	if o.Action != nil {
		stop = o.Action.Stop
	}
	var legends any = []any{}
	if o.Committee != nil && o.Committee.Legends != nil {
		legends = o.Committee.Legends
	}
	return map[string]any{
		"asset": o.Asset, "verdict": o.Verdict.Verdict, "confidence": o.Verdict.Confidence, "p_up": o.PUp,
		"stop": stop, "target": o.Verdict.Target, "legends": legends,
		"bull_summary": o.Verdict.BullSummary, "bear_summary": o.Verdict.BearSummary, "decision_id": o.DecisionID,
	}
}

func translate(ev *session.Event, emit func(ChatEvent)) {
	if ev.Content == nil || ev.Partial {
		return
	}
	for _, p := range ev.Content.Parts {
		switch {
		case p == nil || p.Thought:
		case p.FunctionCall != nil:
			emit(toolEvent(p.FunctionCall.ID, p.FunctionCall.Name, p.FunctionCall.Args, TOOL_RUNNING))
		case p.FunctionResponse != nil:
			emit(toolResult(p.FunctionResponse))
			if p.FunctionResponse.Name == TOOL_COMMITTEE || p.FunctionResponse.Name == TOOL_ORDER {
				emitCommittee(p.FunctionResponse.Response, emit)
			}
		case p.Text != "" && ev.Author == CHAT_AGENT:
			emit(ChatEvent{Type: EventToken, Data: map[string]any{"text": p.Text}})
		}
	}
}

func emitCommittee(resp map[string]any, emit func(ChatEvent)) {
	if card, ok := resp["card"]; ok {
		emit(ChatEvent{Type: EventVerdict, Data: card})
	}
	if proposal, ok := resp["proposal"]; ok {
		emit(ChatEvent{Type: EventProposal, Data: proposal})
	}
}

func errorPayload(err error) map[string]string {
	code := "llm_error"
	switch {
	case errors.Is(err, ErrTurnBudget):
		code = "turn_budget_exceeded"
	case errors.Is(err, context.DeadlineExceeded):
		code = "turn_timeout"
	case errors.Is(err, llm.ErrBudgetExhausted):
		code = "llm_budget_exhausted"
	case errors.Is(err, llm.ErrUnavailable):
		code = "llm_unavailable"
	}
	return map[string]string{"code": code, "message": err.Error()}
}

// The UI keys chips by id and swaps the running chip for its result, so both events carry the same id.
func toolEvent(id, name string, args map[string]any, status string) ChatEvent {
	data := map[string]any{"id": cmp.Or(id, name), "name": name, "status": status}
	if args != nil {
		data["args"] = args
	}
	return ChatEvent{Type: EventToolCall, Data: data}
}

func toolResult(r *genai.FunctionResponse) ChatEvent {
	status := toolStatus(r.Response)
	ev := toolEvent(r.ID, r.Name, nil, status)
	if r.Name == TOOL_FORECAST && status == TOOL_DONE {
		ev.Data.(map[string]any)["result"] = r.Response
	}
	return ev
}

func toolStatus(response map[string]any) string {
	if _, failed := response["error"]; failed {
		return TOOL_ERROR
	}
	return TOOL_DONE
}
