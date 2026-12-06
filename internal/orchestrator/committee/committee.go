package committee

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/genai"
)

const (
	KindCrypto = "crypto"
	KindStock  = "stock"

	DEFAULT_DEBATE_ROUNDS = 2
	// INVESTOR_SUMMARY_MAX_RUNES keeps the PM summary inside one HCS decision message.
	INVESTOR_SUMMARY_MAX_RUNES = 280
	MAX_DEBATE_ROUNDS          = 3
	APP_NAME                   = "herdr-committee"
	USER_ID                    = "committee"

	KEY_BULL    = "bull_case"
	KEY_BEAR    = "bear_case"
	KEY_TRADER  = "trader_proposal"
	KEY_VERDICT = "verdict"
)

type Models struct {
	Quick model.LLM
	Deep  model.LLM
}

type Input struct {
	Asset     string
	Kind      string
	Snapshot  string
	Forecast  string
	Memory    string
	Portfolio string
	Profile   string
	// Analysts limits the research desk to analysts with data; nil runs all of ANALYSTS.
	Analysts []string
	Progress Progress
}

type Turn struct {
	Round int    `json:"round"`
	Side  string `json:"side"`
	Text  string `json:"text"`
}

type LegendVote struct {
	Legend     string  `json:"legend"`
	Signal     string  `json:"signal"`
	Confidence float64 `json:"confidence"`
	Reasoning  string  `json:"reasoning"`
}

type Verdict struct {
	Verdict     string  `json:"verdict"`
	Confidence  float64 `json:"confidence"`
	Stop        string  `json:"stop"`
	Target      string  `json:"target"`
	SizeUSD     string  `json:"size_usd"`
	Rationale   string  `json:"rationale"`
	BullSummary string  `json:"bull_summary"`
	BearSummary string  `json:"bear_summary"`
	// Summary is the investor-facing explanation published on HCS (2-3 sentences, ≤280 chars).
	Summary string `json:"summary"`
}

type Result struct {
	Reports map[string]string `json:"reports"`
	Legends []LegendVote      `json:"legends"`
	Debate  []Turn            `json:"debate"`
	Trader  string            `json:"trader"`
	Risk    map[string]string `json:"risk"`
	Verdict Verdict           `json:"verdict"`
	// Tokens is the committee's total LLM spend, so a calling chat turn can count it against its cap.
	Tokens int64 `json:"tokens"`
}

type transcript struct {
	debate []Turn
	tokens int64
}

func Run(ctx context.Context, m Models, rounds int, in Input) (Result, error) {
	steps := newTracker(in.Progress)
	root, err := build(m, clampRounds(rounds), in, steps.started)
	if err != nil {
		return Result{}, fmt.Errorf("committee: build: %w", err)
	}
	sessions := session.InMemoryService()
	created, err := sessions.Create(ctx, &session.CreateRequest{AppName: APP_NAME, UserID: USER_ID, State: in.state()})
	if err != nil {
		return Result{}, err
	}
	tr, err := execute(ctx, root, sessions, created.Session.ID(), in.Asset, steps)
	if err != nil {
		return Result{}, fmt.Errorf("committee: %w", err)
	}
	got, err := sessions.Get(ctx, &session.GetRequest{AppName: APP_NAME, UserID: USER_ID, SessionID: created.Session.ID()})
	if err != nil {
		return Result{}, err
	}
	return collect(got.Session.State(), in, tr)
}

func clampRounds(rounds int) int {
	if rounds <= 0 {
		return DEFAULT_DEBATE_ROUNDS
	}
	return min(rounds, MAX_DEBATE_ROUNDS)
}

func execute(ctx context.Context, root agent.Agent, sessions session.Service, sessionID, asset string, steps *tracker) (transcript, error) {
	r, err := runner.New(runner.Config{AppName: APP_NAME, Agent: root, SessionService: sessions})
	if err != nil {
		return transcript{}, err
	}
	var tr transcript
	msg := genai.NewContentFromText("Run the committee on "+asset+".", genai.RoleUser)
	for ev, err := range r.Run(ctx, USER_ID, sessionID, msg, agent.RunConfig{}) {
		if err != nil {
			return transcript{}, err
		}
		tr.debate = appendTurn(tr.debate, ev)
		steps.finished(ev)
		if u := ev.UsageMetadata; u != nil {
			tr.tokens += int64(u.PromptTokenCount + u.CandidatesTokenCount)
		}
	}
	return tr, nil
}

func appendTurn(debate []Turn, ev *session.Event) []Turn {
	if (ev.Author != "bull" && ev.Author != "bear") || !ev.IsFinalResponse() || ev.Content == nil {
		return debate
	}
	text := eventText(ev)
	if text == "" {
		return debate
	}
	return append(debate, Turn{Round: len(debate)/2 + 1, Side: ev.Author, Text: text})
}

func eventText(ev *session.Event) string {
	var b strings.Builder
	for _, p := range ev.Content.Parts {
		if p != nil && !p.Thought {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

func (in Input) state() map[string]any {
	return map[string]any{
		"asset": in.Asset, "kind": orDefault(in.Kind, KindCrypto), "snapshot": in.Snapshot, "forecast": orDefault(in.Forecast, "unavailable"),
		"memory": in.Memory, "portfolio": in.Portfolio, "profile": in.Profile,
	}
}

func (in Input) analysts() []string {
	if len(in.Analysts) == 0 {
		return ANALYSTS
	}
	return in.Analysts
}

func collect(state session.State, in Input, tr transcript) (Result, error) {
	res := Result{Reports: map[string]string{}, Risk: map[string]string{}, Debate: tr.debate, Tokens: tr.tokens}
	for _, name := range in.analysts() {
		res.Reports[name] = stateString(state, reportKey(name))
	}
	for _, name := range RISK_TEAM {
		res.Risk[name] = stateString(state, riskKey(name))
	}
	res.Trader = stateString(state, KEY_TRADER)
	res.Legends = legendVotes(state, in.Kind)
	if err := json.Unmarshal([]byte(stateString(state, KEY_VERDICT)), &res.Verdict); err != nil {
		return Result{}, fmt.Errorf("committee: verdict: %w", err)
	}
	res.Verdict.Summary = clip(res.Verdict.Summary, INVESTOR_SUMMARY_MAX_RUNES)
	return res, nil
}

func legendVotes(state session.State, kind string) []LegendVote {
	var votes []LegendVote
	for _, name := range legendsFor(kind) {
		var v LegendVote
		if json.Unmarshal([]byte(stateString(state, legendKey(name))), &v) != nil {
			continue
		}
		v.Legend = name
		votes = append(votes, v)
	}
	return votes
}

func stateString(state session.State, key string) string {
	v, err := state.Get(key)
	if err != nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
