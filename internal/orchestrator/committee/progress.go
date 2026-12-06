package committee

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/session"
)

const (
	STEP_STARTED = "started"
	STEP_DONE    = "done"

	STAGE_ANALYSTS = "analysts"
	STAGE_DEBATE   = "debate"
	STAGE_TRADER   = "trader"
	STAGE_RISK     = "risk"
	STAGE_PM       = "pm"

	SUMMARY_MAX_RUNES  = 160
	MIN_HEADLINE_RUNES = 20
	// TEXT_MAX_RUNES bounds the full-output event payload; real reports stay well under it.
	TEXT_MAX_RUNES = 6000
)

var markdown = strings.NewReplacer("*", "", "#", "", "`", "")

type Step struct {
	Stage   string `json:"stage"`
	Agent   string `json:"agent"`
	Round   int    `json:"round,omitempty"`
	Status  string `json:"status"`
	Summary string `json:"summary,omitempty"`
	Text    string `json:"text,omitempty"`
}

type Progress func(Step)

// tracker turns agent starts and final responses into steps; parallel analysts call it concurrently.
type tracker struct {
	mu     sync.Mutex
	report Progress
	rounds map[string]int
}

func newTracker(report Progress) *tracker {
	return &tracker{report: report, rounds: map[string]int{}}
}

func (t *tracker) started(ctx agent.CallbackContext, _ *model.LLMRequest) (*model.LLMResponse, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	name := ctx.AgentName()
	if stageOf(name) == STAGE_DEBATE {
		t.rounds[name]++
	}
	t.emit(Step{Stage: stageOf(name), Agent: name, Round: t.rounds[name], Status: STEP_STARTED})
	return nil, nil
}

func (t *tracker) finished(ev *session.Event) {
	if ev.Author == "" || !ev.IsFinalResponse() || ev.Content == nil {
		return
	}
	text := eventText(ev)
	if text == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.emit(Step{Stage: stageOf(ev.Author), Agent: ev.Author, Round: t.rounds[ev.Author], Status: STEP_DONE, Summary: summarize(text), Text: fullText(text)})
}

func (t *tracker) emit(s Step) {
	if t.report != nil && s.Stage != "" {
		t.report(s)
	}
}

func stageOf(agent string) string {
	switch {
	case agent == "bull" || agent == "bear":
		return STAGE_DEBATE
	case agent == "trader":
		return STAGE_TRADER
	case agent == "pm":
		return STAGE_PM
	case strings.HasPrefix(agent, "risk_"):
		return STAGE_RISK
	case strings.HasPrefix(agent, "legend_"):
		return STAGE_ANALYSTS
	}
	for _, name := range ANALYSTS {
		if agent == name {
			return STAGE_ANALYSTS
		}
	}
	return ""
}

type structured struct {
	Verdict, Signal, Rationale, Reasoning, Summary string
	Confidence                                     float64
}

// parseStructured recognises legend/PM JSON outputs by their verdict or signal field.
func parseStructured(text string) (structured, bool) {
	var v structured
	ok := json.Unmarshal([]byte(text), &v) == nil && (v.Verdict != "" || v.Signal != "")
	return v, ok
}

// Structured outputs (legends, PM) read better as one line than as raw JSON; prose reports lead with a headline line.
func summarize(text string) string {
	if v, ok := parseStructured(text); ok {
		text = fmt.Sprintf("%s, %.0f%% confident. %s", v.Verdict+v.Signal, v.Confidence, firstNonEmpty(v.Summary, v.Rationale+v.Reasoning))
	} else {
		text = headline(markdown.Replace(text))
	}
	return clip(strings.Join(strings.Fields(markdown.Replace(text)), " "), SUMMARY_MAX_RUNES)
}

// fullText keeps prose markdown as is and renders structured JSON as readable markdown.
func fullText(text string) string {
	if v, ok := parseStructured(text); ok {
		text = fmt.Sprintf("**%s**, %.0f%% confident\n\n%s", v.Verdict+v.Signal, v.Confidence, firstNonEmpty(v.Rationale+v.Reasoning, v.Summary))
	}
	return clip(strings.TrimSpace(text), TEXT_MAX_RUNES)
}

// headline keeps the first line when it is a real headline, else the whole text.
func headline(text string) string {
	first, rest, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if len([]rune(strings.TrimSpace(first))) >= MIN_HEADLINE_RUNES && rest != "" {
		return first
	}
	return text
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}
