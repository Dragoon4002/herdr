package orchestrator

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/snehendu098/herdr/internal/llm/llmtest"
	"github.com/snehendu098/herdr/internal/orchestrator/prompts"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

const validSpec = `{"assets":["hHBAR"],"venue":"saucerswap","timeframe":"1h","indicators":{"rsi":{"type":"rsi","params":{"period":14}}},
	"entry":{"all":[{"lt":["rsi",30]}]},"exit":{"any":[{"gt":["rsi",70]}],"stop":5},
	"sizing":{"type":"risk_pct","value":1},"require_committee":false}`

type fakeValidator struct {
	specs   []json.RawMessage
	results []svc.Validation
}

func (f *fakeValidator) Validate(_ context.Context, spec json.RawMessage) (svc.Validation, error) {
	f.specs = append(f.specs, spec)
	if len(f.results) == 0 {
		return svc.Validation{Valid: true}, nil
	}
	out := f.results[0]
	f.results = f.results[1:]
	return out, nil
}

type fakeCatalog []string

func (f fakeCatalog) Symbols(context.Context) ([]string, error) { return f, nil }

var invalid = svc.Validation{Errors: []svc.ValidationError{{Path: "/spec/entry/all/0", Message: "maximum 1 properties required"}}}

func TestCompileStrategyValidatesSpec(t *testing.T) {
	m := llmtest.New("", llmtest.Text(validSpec))
	v := &fakeValidator{}
	got, err := CompileStrategy(t.Context(), m, v, "buy HBAR when RSI under 30, sell over 70")
	if err != nil || !got.Valid {
		t.Fatalf("got %+v err %v", got, err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(v.specs[0], &parsed); err != nil || parsed["venue"] != "saucerswap" {
		t.Fatalf("validated spec %s", v.specs[0])
	}
	if m.Calls()[0] != "Strategy compiler" {
		t.Fatalf("calls %v", m.Calls())
	}
}

func TestCompileStrategyRepairsOnceWithValidatorErrors(t *testing.T) {
	bad := `{"assets":["HBAR"],"entry":{"all":[{"left":"rsi","op":"<","right":30}]}}`
	m := llmtest.New("", llmtest.Text(bad), llmtest.Text(validSpec))
	v := &fakeValidator{results: []svc.Validation{invalid, {Valid: true}}}
	got, err := CompileStrategy(t.Context(), m, v, "buy HBAR when RSI under 30")
	if err != nil || !got.Valid || len(m.Calls()) != 2 {
		t.Fatalf("got %+v err %v calls %d", got, err, len(m.Calls()))
	}
	retry := m.Requests()[1].Contents[len(m.Requests()[1].Contents)-1].Parts[0].Text
	for _, want := range []string{"buy HBAR when RSI under 30", bad, "/spec/entry/all/0", "maximum 1 properties"} {
		if !strings.Contains(retry, want) {
			t.Fatalf("repair prompt missing %q:\n%s", want, retry)
		}
	}
}

func TestCompileStrategyGivesUpAfterOneRepair(t *testing.T) {
	m := llmtest.New("", llmtest.Text(validSpec), llmtest.Text(validSpec))
	v := &fakeValidator{results: []svc.Validation{invalid, invalid}}
	got, err := CompileStrategy(t.Context(), m, v, "anything")
	if err != nil || got.Valid || len(got.Errors) != 1 || len(m.Calls()) != 2 {
		t.Fatalf("got %+v err %v calls %d", got, err, len(m.Calls()))
	}
}

func TestCompilerPromptExampleIsAValidSpec(t *testing.T) {
	example := regexp.MustCompile("(?s)```json\n(.*?)\n```").FindStringSubmatch(prompts.Get("compiler"))
	if example == nil {
		t.Fatal("compiler prompt has no json example")
	}
	_, errs, err := spec.Validate(t.Context(), json.RawMessage(example[1]), fakeCatalog{"hHBAR"})
	if err != nil || len(errs) > 0 {
		t.Fatalf("example invalid: %v %v", errs, err)
	}
}

func TestSpecSchemaTypesNumbersAndConditions(t *testing.T) {
	exit := specSchema.Properties["exit"]
	if exit.Properties["stop"].Type != "NUMBER" || specSchema.Properties["sizing"].Properties["value"].Type != "NUMBER" {
		t.Fatal("stop and sizing.value must be numbers")
	}
	cond := specSchema.Properties["entry"].Properties["all"].Items
	for _, op := range []string{"lt", "lte", "gt", "gte", "cross_above", "cross_below"} {
		if cond.Properties[op] == nil {
			t.Fatalf("condition missing operator %s", op)
		}
	}
}
