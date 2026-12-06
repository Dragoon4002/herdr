package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/genai"

	"github.com/snehendu098/herdr/internal/orchestrator/prompts"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

const (
	COMPILER_APP  = "herdr-compiler"
	COMPILER_USER = "compiler"
	KEY_SPEC      = "spec"
)

type SpecValidator interface {
	Validate(ctx context.Context, spec json.RawMessage) (svc.Validation, error)
}

type CompileResult struct {
	Spec json.RawMessage `json:"spec"`
	svc.Validation
}

var (
	freeObject = &genai.Schema{Type: genai.TypeObject}
	number     = &genai.Schema{Type: genai.TypeNumber}
	// Operands are an indicator/price ref or a number; the schema converter has no anyOf, so items stay untyped.
	operands  = &genai.Schema{Type: genai.TypeArray, Items: &genai.Schema{}}
	condition = &genai.Schema{Type: genai.TypeObject, Properties: map[string]*genai.Schema{
		"lt": operands, "lte": operands, "gt": operands, "gte": operands, "cross_above": operands, "cross_below": operands,
	}}
	conditions = &genai.Schema{Type: genai.TypeArray, Items: condition}
	specSchema = &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"assets":     {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}},
			"venue":      {Type: genai.TypeString, Enum: []string{"saucerswap", "saucerswap_orderbook", "sodax"}},
			"timeframe":  {Type: genai.TypeString, Enum: []string{"1m", "1h", "1d"}},
			"indicators": freeObject,
			"entry":      {Type: genai.TypeObject, Properties: map[string]*genai.Schema{"all": conditions, "any": conditions}},
			"exit": {Type: genai.TypeObject, Properties: map[string]*genai.Schema{
				"all": conditions, "any": conditions, "stop": number, "target": number,
			}},
			"sizing": {Type: genai.TypeObject, Required: []string{"type", "value"}, Properties: map[string]*genai.Schema{
				"type": {Type: genai.TypeString, Enum: []string{"risk_pct", "fixed"}}, "value": number,
			}},
			"filters":           {Type: genai.TypeObject, Properties: map[string]*genai.Schema{"forecast_p_up_gte": number}},
			"require_committee": {Type: genai.TypeBoolean},
		},
		Required: []string{"assets", "venue", "timeframe", "indicators", "entry", "exit", "sizing", "require_committee"},
	}
)

// CompileStrategy turns plain English into a spec (never code) and has the Strategy Engine validate it.
// An invalid first draft gets one repair pass with the validator's errors.
func CompileStrategy(ctx context.Context, m model.LLM, v SpecValidator, text string) (CompileResult, error) {
	res, err := compileOnce(ctx, m, v, text)
	if err != nil || res.Valid {
		return res, err
	}
	return compileOnce(ctx, m, v, repairPrompt(text, res))
}

func compileOnce(ctx context.Context, m model.LLM, v SpecValidator, text string) (CompileResult, error) {
	a, err := llmagent.New(llmagent.Config{
		Name: "strategy_compiler", Model: m, Instruction: prompts.Get("compiler"),
		OutputKey: KEY_SPEC, OutputSchema: specSchema, IncludeContents: llmagent.IncludeContentsNone,
	})
	if err != nil {
		return CompileResult{}, err
	}
	raw, err := runOnce(ctx, a, COMPILER_APP, text, KEY_SPEC)
	if err != nil {
		return CompileResult{}, fmt.Errorf("compile strategy: %w", err)
	}
	validation, err := v.Validate(ctx, json.RawMessage(raw))
	if err != nil {
		return CompileResult{}, fmt.Errorf("validate strategy: %w", err)
	}
	return CompileResult{Spec: json.RawMessage(raw), Validation: validation}, nil
}

func repairPrompt(text string, prev CompileResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\nYour previous spec was rejected:\n%s\n\nValidator errors:\n", text, prev.Spec)
	for _, e := range prev.Errors {
		fmt.Fprintf(&b, "- %s: %s\n", e.Path, e.Message)
	}
	b.WriteString("\nReturn a corrected spec that follows the grammar exactly.")
	return b.String()
}

// runOnce runs a single ADK agent in a throwaway session and returns one state key.
func runOnce(ctx context.Context, a agent.Agent, app, text, key string) (string, error) {
	sessions := session.InMemoryService()
	r, err := runner.New(runner.Config{AppName: app, Agent: a, SessionService: sessions})
	if err != nil {
		return "", err
	}
	created, err := sessions.Create(ctx, &session.CreateRequest{AppName: app, UserID: COMPILER_USER})
	if err != nil {
		return "", err
	}
	for _, err := range r.Run(ctx, COMPILER_USER, created.Session.ID(), genai.NewContentFromText(text, genai.RoleUser), agent.RunConfig{}) {
		if err != nil {
			return "", err
		}
	}
	got, err := sessions.Get(ctx, &session.GetRequest{AppName: app, UserID: COMPILER_USER, SessionID: created.Session.ID()})
	if err != nil {
		return "", err
	}
	value, err := got.Session.State().Get(key)
	if err != nil {
		return "", err
	}
	s, _ := value.(string)
	return s, nil
}
