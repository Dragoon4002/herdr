package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	PROMPT_CANDLES         = 72
	CACHE_TTL              = 6 * time.Hour

	SOURCE_COMMITTEE = "committee"
	VERDICT_SKIPPED  = "Skipped"
	VERDICT_HOLD     = "Hold"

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
	Publish   Publisher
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
	// CauseEventID lets the executor stamp downstream events depth>0; zero for chat.
	CauseEventID int64 `json:"cause_event_id,omitempty"`
}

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
}

func (p *Pipeline) Run(ctx context.Context, req Request) (Outcome, error) {
	req.Kind = orDefault(req.Kind, KindCrypto)
	snap, err := p.snapshot(ctx, req.Asset, req.Kind)
	if err != nil {
		return Outcome{}, err
	}
	key := fmt.Sprintf("%s|act=%t|skip=%t", snap.cacheKey(), req.Act, req.SkipFilter)
	if out, ok := p.cache.get(key); ok {
		out.Cached = true
		return out, nil
	}
	out, err := p.decide(ctx, req, snap)
	if err != nil {
		return Outcome{}, err
	}
	if !out.failedToAct(req) {
		p.cache.put(key, out)
	}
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
	forecast, pUp, fallbackStop := fc.raw, fc.pUp, fc.fallbackStop
	if pUp != nil && !req.SkipFilter && *pUp < p.threshold() {
		return p.skip(ctx, req, snap, forecast, pUp)
	}
	in := p.input(ctx, snap, forecast)
	res, err := p.Committee(ctx, in)
	if err != nil {
		return Outcome{}, err
	}
	res.Verdict = guardBlindSell(res.Verdict, in.Portfolio)
	stop := firstNonEmpty(fallbackStop, res.Verdict.Stop, snap.atrStop())
	action := p.actionFor(ctx, res.Verdict, snap, stop)
	if action != nil {
		fc.stamp(action)
	}
	id, err := p.Decisions.SaveDecision(ctx, committeeDecision(req, snap, forecast, res, action))
	if err != nil {
		return Outcome{}, err
	}
	out := Outcome{DecisionID: id, Asset: req.Asset, Verdict: res.Verdict, PUp: pUp, Action: action, Committee: &res}
	if action != nil && req.Act {
		action.CauseEventID = req.CauseEventID
		p.propose(ctx, &out)
	}
	return out, nil
}

// forecast returns a 2xATR stop when Kronos is down, which also disables the p_up filter.
func (p *Pipeline) forecast(ctx context.Context, snap Snapshot) forecastInfo {
	res, err := p.Forecast.Run(ctx, svc.ForecastRequest{Asset: snap.Asset, TF: SNAPSHOT_TF, Candles: snap.Candles, Horizon: FORECAST_HORIZON})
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

func (p *Pipeline) input(ctx context.Context, snap Snapshot, forecast string) committee.Input {
	in := committee.Input{Asset: snap.Asset, Kind: snap.Kind, Snapshot: snap.promptJSON(), Forecast: forecast}
	if p.Memory != nil {
		in.Memory = p.Memory.DecisionContext(ctx, snap.Asset)
		in.Profile = p.Memory.Profile(ctx)
	}
	in.Portfolio = PORTFOLIO_UNAVAILABLE
	if raw, err := p.Executor.Call(ctx, svc.ToolPortfolio, map[string]any{}); err == nil {
		in.Portfolio = string(raw)
	}
	return in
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
	raw, _ := json.Marshal(trimmed)
	return string(raw)
}

func committeeDecision(req Request, snap Snapshot, forecast string, res committee.Result, action *svc.Action) Decision {
	return Decision{
		Trigger: triggerOf(req), Source: req.Source, Asset: req.Asset, InputsHash: snap.hash(), Verdict: res.Verdict.Verdict,
		Reports: map[string]any{
			"analysts": res.Reports, "legends": res.Legends, "trader": res.Trader, "risk_team": res.Risk,
			"forecast": json.RawMessage(orDefault(forecast, "null")), "pm": res.Verdict,
		},
		Debate: res.Debate, Action: action,
	}
}

func triggerOf(req Request) json.RawMessage {
	if len(req.Trigger) > 0 {
		return req.Trigger
	}
	raw, _ := json.Marshal(map[string]any{"source": req.Source, "asset": req.Asset})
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
