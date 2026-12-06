package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/orchestrator/committee"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

const (
	KindCrypto = committee.KindCrypto
	KindStock  = committee.KindStock

	DEFAULT_P_UP_THRESHOLD = 0.70
	FORECAST_HORIZON       = 24
	PROMPT_CANDLES         = 24
	PROMPT_NEWS            = 8
	CACHE_TTL              = 6 * time.Hour

	SOURCE_COMMITTEE = "committee"
	VERDICT_SKIPPED  = "Skipped"
	VERDICT_HOLD     = "Hold"
	VERDICT_FAILED   = "Failed"

	STAGE_START   = "start"
	STAGE_VERDICT = "verdict"
	STAGE_FAILED  = "failed"

	PORTFOLIO_UNAVAILABLE = "portfolio unavailable"
)

type MarketData interface {
	History(ctx context.Context, asset, tf string, from, to time.Time) ([]svc.Candle, error)
	News(ctx context.Context, asset string, since time.Time) ([]svc.NewsItem, error)
	Raw(ctx context.Context, path string, query url.Values) (json.RawMessage, error)
}

type Forecaster interface {
	Run(ctx context.Context, req svc.ForecastRequest) (svc.ForecastResult, error)
}

type Executor interface {
	Propose(ctx context.Context, a svc.Action) (svc.ProposeResult, error)
	Call(ctx context.Context, tool string, args any) (json.RawMessage, error)
}

type DecisionWriter interface {
	SaveDecision(ctx context.Context, d Decision) (int64, error)
	SetRiskResult(ctx context.Context, id int64, risk json.RawMessage) error
}

type MemoryProvider interface {
	DecisionContext(ctx context.Context, asset string) string
	Profile(ctx context.Context) string
}

type Publisher func(ctx context.Context, eventType string, payload map[string]any)

type CommitteeFunc func(ctx context.Context, in committee.Input) (committee.Result, error)

type Pipeline struct {
	Market    MarketData
	Forecast  Forecaster
	Executor  Executor
	Decisions DecisionWriter
	Committee CommitteeFunc
	Memory    MemoryProvider
	// Fund is the executor's vault view; nil or failing keeps the pre-fund sizing.
	Fund    FundReader
	Publish Publisher
	// Notify carries committee progress; it must publish notify-only (depth > 0) events.
	Notify    Publisher
	Threshold float64
	cache     resultCache
}

type Request struct {
	Asset      string          `json:"asset"`
	Kind       string          `json:"kind,omitempty"`
	Source     string          `json:"source"`
	Trigger    json.RawMessage `json:"trigger,omitempty"`
	SkipFilter bool            `json:"skip_filter,omitempty"`
	Act        bool            `json:"act,omitempty"`
	// Fresh skips the result cache: a human pressed "Run committee now" and wants a live run.
	Fresh bool `json:"-"`
	// CauseEventID lets the executor stamp downstream events depth>0; zero for chat.
	CauseEventID int64 `json:"cause_event_id,omitempty"`
	// AsOf replays the committee on history up to that instant; acting then uses today's price.
	AsOf time.Time `json:"as_of,omitzero"`
}

func (r Request) replay() bool { return !r.AsOf.IsZero() }

type Outcome struct {
	DecisionID int64              `json:"decision_id"`
	Asset      string             `json:"asset"`
	Verdict    committee.Verdict  `json:"verdict"`
	PUp        *float64           `json:"p_up,omitempty"`
	Skipped    bool               `json:"skipped,omitempty"`
	Cached     bool               `json:"cached,omitempty"`
	Action     *svc.Action        `json:"action,omitempty"`
	Proposal   *svc.ProposeResult `json:"proposal,omitempty"`
	Committee  *committee.Result  `json:"committee,omitempty"`
	Replay     bool               `json:"replay,omitempty"`
	// Mode is the executor's trading mode, read for manual orders so chat states it without an extra tool call.
	Mode string `json:"mode,omitempty"`
	// Note flags a manual order the risk gate will deny as sized, so the manager hears it before clicking Execute.
	Note string `json:"note,omitempty"`
}

func (p *Pipeline) Run(ctx context.Context, req Request) (Outcome, error) {
	req.Asset = fundAsset(req.Asset)
	req.Kind = kindOf(req.Asset, req.Kind)
	req.SkipFilter = req.SkipFilter || req.replay()
	snap, err := p.snapshot(ctx, req.Asset, req.Kind, req.AsOf)
	if err != nil {
		return Outcome{}, err
	}
	key := fmt.Sprintf("%s|act=%t|skip=%t", snap.cacheKey(), req.Act, req.SkipFilter)
	if out, ok := p.cache.get(key); ok && !req.Fresh {
		out.Cached, out.Mode = true, p.mode(ctx)
		return out, nil
	}
	out, err := p.decide(ctx, req, snap)
	if err != nil {
		return Outcome{}, err
	}
	if !out.failedToAct(req) {
		p.cache.put(key, out)
	}
	// Chat reports the mode from here; left to itself the model claims PAPER while the desk is LIVE.
	out.Mode = p.mode(ctx)
	return out, nil
}

// failedToAct keeps a failed proposal retryable instead of replaying it from cache.
func (o Outcome) failedToAct(req Request) bool {
	return req.Act && o.Action != nil && o.Proposal == nil
}

// FORECAST_OFF matches the executor: the user disabled the forecast backend, so its p_up check does not apply.
const FORECAST_OFF = "off"

type forecastInfo struct {
	raw          string
	pUp          *float64
	fallbackStop string
	off          bool
}

// stamp tells the executor's gate what the filter saw; an unavailable forecast stamps nothing, so buys fail closed.
func (f forecastInfo) stamp(a *svc.Action) {
	switch {
	case f.off:
		a.Forecast = FORECAST_OFF
	case f.pUp != nil:
		a.PUp = strconv.FormatFloat(*f.pUp, 'f', -1, 64)
	}
}

func (p *Pipeline) decide(ctx context.Context, req Request, snap Snapshot) (Outcome, error) {
	fc := p.forecast(ctx, snap)
	if fc.pUp != nil && !req.SkipFilter && *fc.pUp < p.threshold() {
		return p.skip(ctx, req, snap, fc.raw, fc.pUp)
	}
	fund := p.fundState(ctx)
	in := p.input(ctx, snap, fc.raw, fund)
	ref, res, err := p.runCommittee(ctx, req, snap, in)
	if err != nil {
		return Outcome{}, err
	}
	res.Verdict = guardBlindSell(res.Verdict, in.Portfolio)
	px := p.pricing(ctx, req, snap)
	action := p.stampedAction(ctx, fc, res.Verdict, snap, fund, px)
	if err := p.record(ctx, ref, committeeDecision(req, snap, fc.raw, res, action, px), res.Verdict, fc.pUp); err != nil {
		return Outcome{}, err
	}
	out := Outcome{DecisionID: ref.id, Asset: req.Asset, Verdict: res.Verdict, PUp: fc.pUp, Action: action, Committee: &res, Replay: req.replay()}
	p.act(ctx, req, &out)
	return out, nil
}

func (p *Pipeline) act(ctx context.Context, req Request, out *Outcome) {
	if out.Action == nil || !req.Act {
		return
	}
	out.Action.CauseEventID = req.CauseEventID
	p.propose(ctx, out)
}

// pricing is the fill price plus the factor that moves the PM's stop/target onto it; a replay acts at today's price or not at all.
type pricing struct{ px, scale, asOf float64 }

func (p *Pipeline) pricing(ctx context.Context, req Request, snap Snapshot) pricing {
	last := snap.lastClose()
	if !req.replay() {
		return pricing{px: last, scale: 1, asOf: last}
	}
	if !req.Act {
		return pricing{asOf: last}
	}
	now := p.livePrice(ctx, snap.Asset)
	return pricing{px: now, scale: now / last, asOf: last}
}

func (p *Pipeline) stampedAction(ctx context.Context, fc forecastInfo, v committee.Verdict, snap Snapshot, fund fundState, px pricing) *svc.Action {
	action := p.actionFor(ctx, v, snap, fund, px.px)
	if action == nil {
		return nil
	}
	action.Stop = rescale(firstNonEmpty(fc.fallbackStop, v.Stop, snap.atrStop()), px.scale)
	action.Target = rescale(v.Target, px.scale)
	fc.stamp(action)
	return action
}

func rescale(level string, scale float64) string {
	if level == "" || scale == 1 {
		return level
	}
	return strconv.FormatFloat(parseFloat(level)*scale, 'g', 8, 64)
}

// runRef names one committee run in progress events; replays carry their label on every event.
type runRef struct {
	id    int64
	asset string
	asOf  time.Time
}

func (p *Pipeline) record(ctx context.Context, ref runRef, d Decision, v committee.Verdict, pUp *float64) error {
	d.ID = ref.id
	if _, err := p.Decisions.SaveDecision(ctx, d); err != nil {
		return err
	}
	p.step(ctx, ref, committee.Step{Stage: STAGE_VERDICT, Status: committee.STEP_DONE, Summary: firstNonEmpty(v.Summary, verdictLine(v))},
		map[string]any{"verdict": v.Verdict, "confidence": v.Confidence, "p_up": pUp, "line": verdictLine(v)})
	return nil
}

// runCommittee reserves the decision first so every progress step can point at it.
func (p *Pipeline) runCommittee(ctx context.Context, req Request, snap Snapshot, in committee.Input) (runRef, committee.Result, error) {
	ref := runRef{asset: req.Asset, asOf: req.AsOf}
	id, err := p.Decisions.SaveDecision(ctx, Decision{Trigger: triggerOf(req), Source: req.Source, Asset: req.Asset, InputsHash: snap.hash()})
	if err != nil {
		return ref, committee.Result{}, err
	}
	ref.id = id
	p.step(ctx, ref, committee.Step{Stage: STAGE_START, Status: committee.STEP_STARTED}, nil)
	in.Progress = func(s committee.Step) { p.step(ctx, ref, s, nil) }
	res, err := p.Committee(ctx, in)
	if err != nil {
		p.fail(ctx, ref, err)
		return ref, committee.Result{}, err
	}
	return ref, res, nil
}

// fail outlives a timed-out run so the reserved decision never stays "running".
func (p *Pipeline) fail(ctx context.Context, ref runRef, cause error) {
	ctx = context.WithoutCancel(ctx)
	failed := Decision{ID: ref.id, Verdict: VERDICT_FAILED, Reports: map[string]any{"reason": cause.Error()}}
	if _, err := p.Decisions.SaveDecision(ctx, failed); err != nil {
		slog.Warn("orchestrator: mark decision failed", "id", ref.id, "err", err)
	}
	p.step(ctx, ref, committee.Step{Stage: STAGE_FAILED, Status: committee.STEP_DONE, Summary: cause.Error()}, nil)
}

func (p *Pipeline) step(ctx context.Context, ref runRef, s committee.Step, extra map[string]any) {
	if p.Notify == nil {
		return
	}
	payload := map[string]any{
		"decision_id": ref.id, "asset": ref.asset, "stage": s.Stage, "agent": s.Agent, "round": s.Round, "status": s.Status, "summary": s.Summary, "text": s.Text,
	}
	if !ref.asOf.IsZero() {
		payload["replay"], payload["as_of"] = true, ref.asOf.UTC().Format(time.RFC3339)
	}
	maps.Copy(payload, extra)
	p.Notify(ctx, events.CommitteeProgress, payload)
}

func verdictLine(v committee.Verdict) string {
	return fmt.Sprintf("%s, %.0f%% confident", v.Verdict, v.Confidence)
}

// forecast returns a 2xATR stop when Kronos is down, which also disables the p_up filter.
func (p *Pipeline) forecast(ctx context.Context, snap Snapshot) forecastInfo {
	res, err := p.Forecast.Run(ctx, svc.ForecastRequest{Asset: snap.Asset, TF: SNAPSHOT_TF, Candles: snap.Candles, Horizon: FORECAST_HORIZON, Fresh: snap.AsOf != nil})
	if errors.Is(err, ErrForecastOff) {
		return forecastInfo{fallbackStop: snap.atrStop(), off: true}
	}
	if err != nil {
		p.Publish(ctx, events.ForecastUnavailable, map[string]any{"asset": snap.Asset, "error": err.Error()})
		return forecastInfo{fallbackStop: snap.atrStop()}
	}
	raw, _ := json.Marshal(res)
	return forecastInfo{raw: string(raw), pUp: &res.PUp}
}

func (p *Pipeline) skip(ctx context.Context, req Request, snap Snapshot, forecast string, pUp *float64) (Outcome, error) {
	d := Decision{Trigger: triggerOf(req), Source: req.Source, Asset: req.Asset, InputsHash: snap.hash(), Verdict: VERDICT_SKIPPED,
		Reports: map[string]any{"forecast": json.RawMessage(forecast), "reason": "p_up below threshold", "threshold": p.threshold()}}
	id, err := p.Decisions.SaveDecision(ctx, d)
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{DecisionID: id, Asset: req.Asset, PUp: pUp, Skipped: true, Verdict: committee.Verdict{Verdict: VERDICT_SKIPPED}}, nil
}

func (p *Pipeline) input(ctx context.Context, snap Snapshot, forecast string, fund fundState) committee.Input {
	in := committee.Input{Asset: snap.Asset, Kind: snap.Kind, Snapshot: snap.promptJSON(), Forecast: forecast, Analysts: analystsFor(snap)}
	if p.Memory != nil {
		in.Memory = p.Memory.DecisionContext(ctx, snap.Asset)
		in.Profile = p.Memory.Profile(ctx)
	}
	if fund.ok {
		in.Portfolio = fundContext(fund.fund, snap.Asset)
		return in
	}
	in.Portfolio = PORTFOLIO_UNAVAILABLE
	if raw, err := p.Executor.Call(ctx, svc.ToolPortfolio, map[string]any{}); err == nil {
		in.Portfolio = string(raw)
	}
	return in
}

// analystsFor skips analysts whose data is absent, which saves tokens and avoids "insufficient data" filler on camera.
func analystsFor(s Snapshot) []string {
	names := []string{"technical", "news"}
	if hasRows(s.Pools, "pools") {
		names = append(names, "onchain")
	}
	if hasRows(s.Funding, "rows") {
		names = append(names, "derivatives")
	}
	return names
}

func hasRows(raw json.RawMessage, key string) bool {
	var body map[string][]json.RawMessage
	return json.Unmarshal(raw, &body) == nil && len(body[key]) > 0
}

// guardBlindSell refuses to size a sell against positions we could not read.
func guardBlindSell(v committee.Verdict, portfolio string) committee.Verdict {
	if portfolio != PORTFOLIO_UNAVAILABLE || !isSell(v.Verdict) {
		return v
	}
	v.Verdict = VERDICT_HOLD
	v.Rationale = "forced Hold: " + PORTFOLIO_UNAVAILABLE + ". " + v.Rationale
	return v
}

func (p *Pipeline) propose(ctx context.Context, out *Outcome) {
	out.Action.DecisionID = out.DecisionID
	res, err := p.Executor.Propose(ctx, *out.Action)
	risk, _ := json.Marshal(res)
	if err != nil {
		risk, _ = json.Marshal(map[string]string{"error": err.Error()})
	} else {
		out.Proposal = &res
	}
	_ = p.Decisions.SetRiskResult(ctx, out.DecisionID, risk)
}

func (p *Pipeline) threshold() float64 {
	if p.Threshold <= 0 {
		return DEFAULT_P_UP_THRESHOLD
	}
	return p.Threshold
}

func (s Snapshot) promptJSON() string {
	trimmed := s
	trimmed.Candles = s.Candles[max(0, len(s.Candles)-PROMPT_CANDLES):]
	trimmed.News = s.News[:min(len(s.News), PROMPT_NEWS)]
	raw, _ := json.Marshal(struct {
		Snapshot
		Stats marketStats `json:"stats"`
	}{trimmed, statsOf(s.Candles)})
	return string(raw)
}

func committeeDecision(req Request, snap Snapshot, forecast string, res committee.Result, action *svc.Action, px pricing) Decision {
	reports := map[string]any{
		"analysts": res.Reports, "legends": res.Legends, "trader": res.Trader, "risk_team": res.Risk,
		"forecast": json.RawMessage(orDefault(forecast, "null")), "pm": res.Verdict,
	}
	if req.replay() {
		reports["replay"] = replayReport(req, px)
	}
	return Decision{
		Trigger: triggerOf(req), Source: req.Source, Asset: req.Asset, InputsHash: snap.hash(), Verdict: res.Verdict.Verdict,
		Reports: reports, Debate: res.Debate, Action: action,
	}
}

func replayReport(req Request, px pricing) map[string]any {
	report := map[string]any{"as_of": req.AsOf.UTC().Format(time.RFC3339), "act": req.Act, "price_as_of": px.asOf, "priced_at": "historical"}
	if req.Act {
		report["priced_at"], report["price_now"] = "current", px.px
	}
	return report
}

func triggerOf(req Request) json.RawMessage {
	if len(req.Trigger) > 0 {
		return req.Trigger
	}
	trigger := map[string]any{"source": req.Source, "asset": req.Asset}
	if req.replay() {
		trigger["mode"], trigger["as_of"], trigger["act"] = "replay", req.AsOf.UTC().Format(time.RFC3339), req.Act
	}
	raw, _ := json.Marshal(trigger)
	return raw
}

type resultCache struct {
	mu      sync.Mutex
	entries map[string]cacheEntry
}

type cacheEntry struct {
	out Outcome
	at  time.Time
}

func (c *resultCache) get(key string) (Outcome, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || time.Since(e.at) > CACHE_TTL {
		return Outcome{}, false
	}
	return e.out, true
}

func (c *resultCache) put(key string, out Outcome) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]cacheEntry{}
	}
	for k, e := range c.entries {
		if time.Since(e.at) > CACHE_TTL {
			delete(c.entries, k)
		}
	}
	c.entries[key] = cacheEntry{out: out, at: time.Now()}
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
