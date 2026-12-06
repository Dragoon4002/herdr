package committee

import (
	"strings"
	"sync"
	"testing"

	"github.com/snehendu098/herdr/internal/llm/llmtest"
)

type stepLog struct {
	mu    sync.Mutex
	steps []Step
}

func (l *stepLog) add(s Step) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.steps = append(l.steps, s)
}

func (l *stepLog) find(agent, status string, round int) (Step, bool) {
	for _, s := range l.steps {
		if s.Agent == agent && s.Status == status && s.Round == round {
			return s, true
		}
	}
	return Step{}, false
}

func TestProgressReportsEveryAgentStartAndFinish(t *testing.T) {
	log := &stepLog{}
	in := input(KindCrypto)
	in.Progress = log.add
	if _, err := Run(t.Context(), Models{Quick: llmtest.New(""), Deep: llmtest.New("Overweight")}, 2, in); err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"technical", "news", "onchain", "derivatives", "legend_druckenmiller", "trader", "risk_aggressive", "risk_neutral", "risk_conservative", "pm"} {
		if _, ok := log.find(agent, STEP_STARTED, 0); !ok {
			t.Errorf("no start for %s", agent)
		}
		if s, ok := log.find(agent, STEP_DONE, 0); !ok || s.Summary == "" || s.Text == "" {
			t.Errorf("no summarised finish for %s: %+v", agent, s)
		}
	}
	for _, side := range []string{"bull", "bear"} {
		for round := 1; round <= 2; round++ {
			if s, ok := log.find(side, STEP_DONE, round); !ok || s.Stage != STAGE_DEBATE {
				t.Errorf("no %s round %d: %+v", side, round, log.steps)
			}
		}
	}
	last := log.steps[len(log.steps)-1]
	if last.Agent != "pm" || last.Status != STEP_DONE || !strings.Contains(last.Summary, "Overweight") {
		t.Fatalf("last step %+v", last)
	}
}

func TestSummaryClipsLongReports(t *testing.T) {
	got := summarize(strings.Repeat("word ", 100))
	if len([]rune(got)) > SUMMARY_MAX_RUNES+1 || !strings.HasSuffix(got, "…") {
		t.Fatalf("summary %q", got)
	}
}

func TestSummaryLeadsWithHeadline(t *testing.T) {
	got := summarize("**bullish: RSI 24 oversold, -17% from 21d high**\nLonger analysis follows here.")
	if got != "bullish: RSI 24 oversold, -17% from 21d high" {
		t.Fatalf("summary %q", got)
	}
	pm := summarize(`{"verdict":"Buy","confidence":72,"rationale":"r","summary":"We bought the dip."}`)
	if pm != "Buy, 72% confident. We bought the dip." {
		t.Fatalf("pm summary %q", pm)
	}
}

func TestFullTextKeepsMarkdown(t *testing.T) {
	report := "**bullish**\n\n- RSI 24\n- " + strings.Repeat("long ", 100) + "end"
	if got := fullText(report); got != report {
		t.Fatalf("text %q", got)
	}
}

func TestFullTextRendersStructuredOutput(t *testing.T) {
	got := fullText(`{"verdict":"Hold","confidence":95,"rationale":"Range-bound; wait."}`)
	if got != "**Hold**, 95% confident\n\nRange-bound; wait." {
		t.Fatalf("text %q", got)
	}
}

func TestFullTextClipsHugeOutput(t *testing.T) {
	got := fullText(strings.Repeat("x", 2*TEXT_MAX_RUNES))
	if len([]rune(got)) != TEXT_MAX_RUNES || !strings.HasSuffix(got, "…") {
		t.Fatalf("len %d", len([]rune(got)))
	}
}
