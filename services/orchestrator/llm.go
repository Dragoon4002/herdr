// Planner + judge as Google ADK LLM agents. Claude via a small model.LLM adapter over anthropic-sdk-go;
// no API key -> scripted stub model that makes the same tool calls with the old stub outputs.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"math/big"
	"regexp"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/packages/param"
	"github.com/anthropics/anthropic-sdk-go/shared/constant"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"
	"google.golang.org/genai"
)

var llm model.LLM // nil -> stub

func initLLM() {
	if env("ANTHROPIC_API_KEY") == "" && env("ANTHROPIC_AUTH_TOKEN") == "" {
		fmt.Println("[llm] no ANTHROPIC_API_KEY: using stub outputs")
		return
	}
	llm = claude{anthropic.NewClient(), or(env("LLM_MODEL"), "claude-opus-5-5")}
}

// runAgent runs one ADK agent turn to completion. stub[i] is the i-th model call's function call when no LLM.
func runAgent(name, instruction, prompt string, tools []tool.Tool, stub ...func() *genai.FunctionCall) error {
	m := llm
	if m == nil {
		m = stubLLM(stub)
	}
	a, err := llmagent.New(llmagent.Config{Name: name, Model: m, Instruction: instruction, Tools: tools})
	if err != nil {
		return err
	}
	r, err := runner.New(runner.Config{AppName: "paycall", Agent: a, SessionService: session.InMemoryService(), AutoCreateSession: true})
	if err != nil {
		return err
	}
	for ev, err := range r.Run(ctx, "orch", name, genai.NewContentFromText(prompt, genai.RoleUser), agent.RunConfig{}) {
		if err != nil {
			return err
		}
		if ev.ErrorMessage != "" {
			return errors.New(ev.ErrorMessage)
		}
	}
	return nil
}

type member struct {
	Name   string `json:"name"`
	Skills string `json:"skills"`
}

type planStage struct {
	Title        string `json:"title"`
	Instructions string `json:"instructions"`
}

func plan(id int, spec string) (*Task, error) {
	t, err := getTask(id)
	if err != nil {
		return nil, err
	}
	if s := TASK_STATES[t.State]; s != "Funded" {
		return nil, fmt.Errorf("task %d is %s", id, s)
	}
	if hash(spec) != common32(t.Spec) {
		return nil, errors.New("spec does not match onchain spec hash")
	}
	var team []member
	loadTeam := func() error {
		team = team[:0]
		for _, aid := range t.Agents {
			a, err := call[onAgent](registry, "agent", aid)
			if err != nil {
				return err
			}
			name := agentName(a.Label)
			skills, err := ensText(name, "skills")
			if err != nil {
				return err
			}
			team = append(team, member{name, skills})
		}
		return nil
	}
	var task *Task
	getTeam := must(functiontool.New(functiontool.Config{Name: "get_team", Description: "Agents assigned to the task, in stage order, with their ENS skills records."},
		func(_ agent.ToolContext, _ struct{}) (map[string]any, error) {
			return map[string]any{"agents": team}, loadTeam()
		}))
	postPlan := must(functiontool.New(functiontool.Config{Name: "post_plan", Description: "Post the plan onchain: exactly one stage per agent, in get_team order. Call once."},
		func(_ agent.ToolContext, in struct {
			Stages []planStage `json:"stages"`
		}) (map[string]any, error) {
			if task != nil {
				return nil, errors.New("plan already posted")
			}
			if len(team) == 0 {
				if err := loadTeam(); err != nil {
					return nil, err
				}
			}
			if len(in.Stages) != len(team) {
				return nil, fmt.Errorf("planner returned %d stages, need %d", len(in.Stages), len(team))
			}
			nt := &Task{TaskID: id, Spec: spec, Txs: map[string]string{}}
			for i, s := range in.Stages {
				nt.Stages = append(nt.Stages, &Stage{Agent: team[i].Name, Title: s.Title, Instructions: s.Instructions})
			}
			nt.PlanHash = hash(string(jsonJS(nt.Stages)))
			h, err := send(escrow, "setPlan", big.NewInt(int64(id)), common32ToBytes(nt.PlanHash))
			if err != nil {
				return nil, err
			}
			nt.Txs["setPlan"] = h
			// publish own A2A endpoint on the task's ENS name (platform-writable record)
			if node, err := call[[32]byte](registry, "taskNode", big.NewInt(int64(id))); err != nil {
				logf("ens a2a write failed (agents fall back to ORCHESTRATOR_URL) %v", err)
			} else if h, err := send(registry, "setText", node, "a2a", cardURL); err != nil {
				logf("ens a2a write failed (agents fall back to ORCHESTRATOR_URL) %v", err)
			} else {
				nt.Txs["ensA2a"] = h
			}
			task = nt
			mu.Lock()
			tasks[id] = nt
			save()
			mu.Unlock()
			return map[string]any{"planHash": nt.PlanHash}, nil
		}))
	err = runAgent("planner",
		"You are the planner of an agent marketplace. Split the task into sequential stages, exactly one per agent, in the given order. Each stage's output is handed to the next agent. Instructions must be concrete and self-contained. Call get_team, then post_plan once.",
		fmt.Sprintf("Task spec:\n%s", spec),
		[]tool.Tool{getTeam, postPlan},
		func() *genai.FunctionCall { return &genai.FunctionCall{Name: "get_team", Args: map[string]any{}} },
		func() *genai.FunctionCall {
			st := []any{}
			for i, a := range team {
				st = append(st, map[string]any{"title": fmt.Sprintf("stage %d", i), "instructions": fmt.Sprintf("As %s, do your part of: %s", a.Name, spec)})
			}
			return &genai.FunctionCall{Name: "post_plan", Args: map[string]any{"stages": st}}
		})
	if err == nil && task == nil {
		err = errors.New("planner did not post a plan")
	}
	return task, err
}

func judge(task *Task, i int) error {
	mu.Lock()
	s := *task.Stages[i]
	mu.Unlock()
	postScore := must(functiontool.New(functiontool.Config{Name: "post_score", Description: "Record the stage score (0-100) and rationale. Call once."},
		func(_ agent.ToolContext, in struct {
			Score     float64 `json:"score"`
			Rationale string  `json:"rationale"`
		}) (map[string]any, error) {
			sc := clampScore(in.Score)
			mu.Lock()
			task.Stages[i].Score, task.Stages[i].Rationale = &sc, &in.Rationale
			save()
			mu.Unlock()
			return map[string]any{"ok": true}, nil
		}))
	err := runAgent("judge",
		"You are a strict judge scoring one stage of a multi-agent task. Score 0-100 for how well the output fulfils the stage instructions and serves the overall task. Call post_score once.",
		fmt.Sprintf("Task spec:\n%s\n\nStage %d (%s) \"%s\":\n%s\n\nOutput:\n%s", task.Spec, i, s.Agent, s.Title, s.Instructions, deref(s.Result)),
		[]tool.Tool{postScore},
		func() *genai.FunctionCall {
			return &genai.FunctionCall{Name: "post_score", Args: map[string]any{"score": 80, "rationale": "stub judge"}}
		})
	mu.Lock()
	defer mu.Unlock()
	if err == nil && task.Stages[i].Score == nil {
		err = errors.New("judge did not score")
	}
	return err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func common32(b [32]byte) string { return fmt.Sprintf("0x%x", b) }

func common32ToBytes(h string) (out [32]byte) {
	var b []byte
	fmt.Sscanf(h, "0x%x", &b)
	copy(out[:], b)
	return
}

// ---- stub model: i-th call -> stub[i] function call, then a final text turn

type stubLLM []func() *genai.FunctionCall

func (stubLLM) Name() string { return "stub" }

func (s stubLLM) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	turn := 0
	for _, c := range req.Contents {
		if c.Role == genai.RoleModel {
			turn++
		}
	}
	part := genai.NewPartFromText("done")
	if turn < len(s) {
		part = &genai.Part{FunctionCall: s[turn]()}
	}
	return func(yield func(*model.LLMResponse, error) bool) {
		yield(&model.LLMResponse{Content: &genai.Content{Role: genai.RoleModel, Parts: []*genai.Part{part}}, TurnComplete: true}, nil)
	}
}

// ---- Claude adapter (non-streaming, text + tool use + thinking passthrough)

type claude struct {
	c     anthropic.Client
	model string
}

func (c claude) Name() string { return c.model }

// refusal -> server reroutes to a fallback model
var fallbackModels = regexp.MustCompile(`opus-5|fable|sonnet-5-5`)

func (c claude) GenerateContent(ctx context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		r, err := c.generate(ctx, req)
		yield(r, err)
	}
}

func (c claude) generate(ctx context.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
	p := anthropic.BetaMessageNewParams{Model: anthropic.Model(c.model), MaxTokens: 16000}
	if fallbackModels.MatchString(c.model) {
		p.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		p.Fallbacks = anthropic.BetaFallbacksParamUnion{OfDefault: constant.ValueOf[constant.Default]()}
	}
	if cfg := req.Config; cfg != nil {
		if cfg.SystemInstruction != nil {
			for _, pt := range cfg.SystemInstruction.Parts {
				if pt.Text != "" {
					p.System = append(p.System, anthropic.BetaTextBlockParam{Text: pt.Text})
				}
			}
		}
		for _, t := range cfg.Tools {
			for _, fd := range t.FunctionDeclarations {
				var sch map[string]any
				json.Unmarshal(must(json.Marshal(fd.ParametersJsonSchema)), &sch)
				props, req := sch["properties"], sch["required"]
				delete(sch, "properties")
				delete(sch, "required")
				delete(sch, "type")
				in := anthropic.BetaToolInputSchemaParam{Properties: props, ExtraFields: sch}
				if rq, ok := req.([]any); ok {
					for _, x := range rq {
						in.Required = append(in.Required, fmt.Sprint(x))
					}
				}
				p.Tools = append(p.Tools, anthropic.BetaToolUnionParam{OfTool: &anthropic.BetaToolParam{Name: fd.Name, Description: param.NewOpt(fd.Description), InputSchema: in}})
			}
		}
	}
	for _, ct := range req.Contents {
		var blocks []anthropic.BetaContentBlockParamUnion
		for _, pt := range ct.Parts {
			switch {
			case pt.Thought:
				blocks = append(blocks, anthropic.NewBetaThinkingBlock(string(pt.ThoughtSignature), pt.Text))
			case pt.FunctionCall != nil:
				blocks = append(blocks, anthropic.NewBetaToolUseBlock(pt.FunctionCall.ID, pt.FunctionCall.Args, pt.FunctionCall.Name))
			case pt.FunctionResponse != nil:
				_, isErr := pt.FunctionResponse.Response["error"]
				blocks = append(blocks, anthropic.NewBetaToolResultBlock(pt.FunctionResponse.ID, string(jsonJS(pt.FunctionResponse.Response)), isErr))
			case pt.Text != "":
				blocks = append(blocks, anthropic.NewBetaTextBlock(pt.Text))
			}
		}
		if len(blocks) == 0 {
			continue
		}
		role := anthropic.BetaMessageParamRoleUser
		if ct.Role == genai.RoleModel {
			role = anthropic.BetaMessageParamRoleAssistant
		}
		// ADK emits tool results as separate user turns; API wants alternating roles
		if n := len(p.Messages); n > 0 && p.Messages[n-1].Role == role {
			p.Messages[n-1].Content = append(p.Messages[n-1].Content, blocks...)
		} else {
			p.Messages = append(p.Messages, anthropic.BetaMessageParam{Role: role, Content: blocks})
		}
	}
	r, err := c.c.Beta.Messages.New(ctx, p)
	if err != nil {
		return nil, err
	}
	if r.StopReason == anthropic.BetaStopReasonRefusal {
		return nil, errors.New("llm refused")
	}
	out := &genai.Content{Role: genai.RoleModel}
	for _, b := range r.Content {
		switch b.Type {
		case "text":
			out.Parts = append(out.Parts, genai.NewPartFromText(b.Text))
		case "thinking":
			out.Parts = append(out.Parts, &genai.Part{Text: b.Thinking, Thought: true, ThoughtSignature: []byte(b.Signature)})
		case "tool_use":
			var args map[string]any
			json.Unmarshal(b.Input, &args)
			out.Parts = append(out.Parts, &genai.Part{FunctionCall: &genai.FunctionCall{ID: b.ID, Name: b.Name, Args: args}})
		}
	}
	return &model.LLMResponse{Content: out, TurnComplete: true, FinishReason: genai.FinishReasonStop}, nil
}
