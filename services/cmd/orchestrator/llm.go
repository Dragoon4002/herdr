// no LLM_API_KEY -> scripted stub model making the same tool calls
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"math/big"
	"net/http"
	"strings"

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
	if env("LLM_API_KEY") == "" {
		fmt.Println("[llm] no LLM_API_KEY: using stub outputs")
		return
	}
	llm = oai{strings.TrimSuffix(or(env("LLM_BASE_URL"), "https://api.groq.com/openai/v1"), "/"), env("LLM_API_KEY"), or(env("LLM_MODEL"), "qwen/qwen3.8-27b")}
}

// stub[i]: i-th model call's function call when no LLM.
// done: the required tool landed; weaker models answer in text or exhaust tool_use_failed retries, so rerun (max 3)
func runAgent(name, instruction, prompt string, tools []tool.Tool, done func() bool, stub ...func() *genai.FunctionCall) error {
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
	var last error
	for try := 1; try <= 3 && !done(); try++ {
		if try > 1 {
			logf("%s did not call its tool (%v), rerun %d", name, last, try)
		}
		for ev, err := range r.Run(ctx, "orch", fmt.Sprint(name, try), genai.NewContentFromText(prompt, genai.RoleUser), agent.RunConfig{}) {
			if err == nil && ev.ErrorMessage != "" {
				err = errors.New(ev.ErrorMessage)
			}
			if last = err; err != nil {
				break
			}
		}
	}
	if done() {
		return nil
	}
	return last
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
	mu.Lock()
	if tasks[id] == nil {
		tasks[id] = &Task{TaskID: id, Spec: spec, Txs: map[string]string{}}
	}
	setStatus(tasks[id], "planning", nil)
	mu.Unlock()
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
			nt := &Task{TaskID: id, Spec: spec, Status: "planned", Txs: map[string]string{}}
			for i, s := range in.Stages {
				nt.Stages = append(nt.Stages, &Stage{Agent: team[i].Name, Title: s.Title, Instructions: s.Instructions})
			}
			nt.PlanHash = hash(string(jsonJS(nt.Stages)))
			h, err := send(escrow, "setPlan", big.NewInt(int64(id)), common32ToBytes(nt.PlanHash))
			if err != nil {
				return nil, err
			}
			nt.Txs["setPlan"] = h
			// task ENS a2a record is platform-writable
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
		"You are the planner of an agent marketplace. Split the task into sequential stages, exactly one per agent, in the given order. Each stage's output is handed to the next agent. Instructions must be concrete and self-contained. Call get_team, then post_plan once. Never answer in plain text: your only output is the post_plan call.",
		fmt.Sprintf("Task spec:\n%s", spec),
		[]tool.Tool{getTeam, postPlan}, func() bool { return task != nil },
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
		"You are a strict judge scoring one stage of a multi-agent task. Score 0-100 for how well the output fulfils the stage instructions and serves the overall task. Always respond by calling post_score exactly once; never answer in plain text.",
		fmt.Sprintf("Task spec:\n%s\n\nStage %d (%s) \"%s\":\n%s\n\nOutput:\n%s", task.Spec, i, s.Agent, s.Title, s.Instructions, deref(s.Result)),
		[]tool.Tool{postScore}, func() bool { mu.Lock(); defer mu.Unlock(); return task.Stages[i].Score != nil },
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

// OpenAI-compatible chat completions; works with any provider exposing /chat/completions
type oai struct{ base, key, model string }

func (o oai) Name() string { return o.model }

func (o oai) GenerateContent(ctx context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		r, err := o.generate(ctx, req)
		yield(r, err)
	}
}

type oaiCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type oaiMsg struct {
	Role       string    `json:"role"`
	Content    string    `json:"content"`
	ToolCalls  []oaiCall `json:"tool_calls,omitempty"`
	ToolCallID string    `json:"tool_call_id,omitempty"`
}

func (o oai) generate(ctx context.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
	var msgs []oaiMsg
	var tools []any
	if cfg := req.Config; cfg != nil {
		if cfg.SystemInstruction != nil {
			var sys []string
			for _, pt := range cfg.SystemInstruction.Parts {
				sys = append(sys, pt.Text)
			}
			msgs = append(msgs, oaiMsg{Role: "system", Content: strings.Join(sys, "\n")})
		}
		for _, t := range cfg.Tools {
			for _, fd := range t.FunctionDeclarations {
				tools = append(tools, map[string]any{"type": "function", "function": map[string]any{"name": fd.Name, "description": fd.Description, "parameters": fd.ParametersJsonSchema}})
			}
		}
	}
	for _, ct := range req.Contents {
		m := oaiMsg{Role: "user"}
		if ct.Role == genai.RoleModel {
			m.Role = "assistant"
		}
		for _, pt := range ct.Parts {
			switch {
			case pt.Thought:
			case pt.FunctionCall != nil:
				c := oaiCall{ID: pt.FunctionCall.ID, Type: "function"}
				c.Function.Name, c.Function.Arguments = pt.FunctionCall.Name, string(jsonJS(pt.FunctionCall.Args))
				m.ToolCalls = append(m.ToolCalls, c)
			case pt.FunctionResponse != nil:
				msgs = append(msgs, oaiMsg{Role: "tool", ToolCallID: pt.FunctionResponse.ID, Content: string(jsonJS(pt.FunctionResponse.Response))})
			default:
				m.Content += pt.Text
			}
		}
		if m.Content != "" || len(m.ToolCalls) > 0 {
			msgs = append(msgs, m)
		}
	}
	body := map[string]any{"model": o.model, "messages": msgs}
	if len(tools) > 0 {
		body["tools"], body["tool_choice"] = tools, "auto"
	}
	var res struct {
		Choices []struct {
			Message      oaiMsg `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	// Groq sometimes 400s with tool_use_failed on a malformed tool call; a resample usually fixes it
	for try := 1; ; try++ {
		err := o.post(ctx, jsonJS(body), &res)
		if err == nil || try == 3 || !strings.Contains(err.Error(), "tool_use_failed") {
			if err != nil {
				return nil, err
			}
			break
		}
		logf("llm tool_use_failed, retrying: %.200s", err)
	}
	if len(res.Choices) == 0 {
		return nil, errors.New("llm returned no choices")
	}
	msg := res.Choices[0].Message
	out := &genai.Content{Role: genai.RoleModel}
	if msg.Content != "" {
		out.Parts = append(out.Parts, genai.NewPartFromText(msg.Content))
	}
	for _, c := range msg.ToolCalls {
		var args map[string]any
		if err := json.Unmarshal([]byte(or(c.Function.Arguments, "{}")), &args); err != nil {
			return nil, fmt.Errorf("bad tool args for %s: %w", c.Function.Name, err)
		}
		out.Parts = append(out.Parts, &genai.Part{FunctionCall: &genai.FunctionCall{ID: c.ID, Name: c.Function.Name, Args: args}})
	}
	return &model.LLMResponse{Content: out, TurnComplete: true, FinishReason: genai.FinishReasonStop}, nil
}

func (o oai) post(ctx context.Context, body []byte, out any) error {
	r, err := http.NewRequestWithContext(ctx, "POST", o.base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+o.key)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return fmt.Errorf("llm %d: %s", resp.StatusCode, b)
	}
	return json.Unmarshal(b, out)
}
