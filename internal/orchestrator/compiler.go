package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"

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
	specSchema = &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"assets":            {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}},
			"venue":             {Type: genai.TypeString, Enum: []string{"saucerswap", "saucerswap_orderbook", "sodax"}},
			"timeframe":         {Type: genai.TypeString},
			"indicators":        freeObject,
			"entry":             freeObject,
			"exit":              freeObject,
			"sizing":            freeObject,
			"filters":           freeObject,
			"require_committee": {Type: genai.TypeBoolean},
		},
		Required: []string{"assets", "venue", "timeframe", "indicators", "entry", "exit", "sizing", "require_committee"},
	}
)

// CompileStrategy turns plain English into a spec (never code) and has the Strategy Engine validate it.
func CompileStrategy(ctx context.Context, m model.LLM, v SpecValidator, text string) (CompileResult, error) {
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
