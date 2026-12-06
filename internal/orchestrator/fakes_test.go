package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/snehendu098/herdr/internal/orchestrator/committee"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

type fakeMarket struct {
	candles []svc.Candle
	news    []svc.NewsItem
	lastTo  time.Time
}

func newFakeMarket() *fakeMarket {
	var candles []svc.Candle
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := range 30 {
		px := 0.09 + float64(i%5)*0.001
		candles = append(candles, svc.Candle{TS: start.Add(time.Duration(i) * time.Hour),
			O: fmt.Sprint(px), H: fmt.Sprint(px + 0.002), L: fmt.Sprint(px - 0.002), C: fmt.Sprint(px), V: "100"})
	}
	return &fakeMarket{candles: candles, news: []svc.NewsItem{{ID: "n1", Title: "HBAR news"}}}
}

func (m *fakeMarket) lastClose() float64 { return parseFloat(m.candles[len(m.candles)-1].C) }

func (m *fakeMarket) History(_ context.Context, _, _ string, _, to time.Time) ([]svc.Candle, error) {
	m.lastTo = to
	return m.candles, nil
}

func (m *fakeMarket) News(context.Context, string, time.Time) ([]svc.NewsItem, error) {
	return m.news, nil
}

func (m *fakeMarket) Raw(_ context.Context, path string, _ url.Values) (json.RawMessage, error) {
	if path == "/sodax/tokens" {
		return json.RawMessage(`{"tokens":[{"symbol":"HBAR","decimals":8}]}`), nil
	}
	return json.RawMessage(`{"px":"0.093"}`), nil
}

type fakeForecast struct {
	pUp  float64
	err  error
	seen *[]svc.ForecastRequest
}

func (f fakeForecast) Run(_ context.Context, req svc.ForecastRequest) (svc.ForecastResult, error) {
	if f.seen != nil {
		*f.seen = append(*f.seen, req)
	}
	return svc.ForecastResult{PUp: f.pUp, Regime: "up"}, f.err
}

var errForecastDown = errors.New("forecast_unavailable")

func svcNews(id string) svc.NewsItem { return svc.NewsItem{ID: id, Title: id} }

type fakeExec struct {
	mu         sync.Mutex
	proposed   []svc.Action
	proposeErr error
	callErr    error
}

func (e *fakeExec) Propose(_ context.Context, a svc.Action) (svc.ProposeResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.proposed = append(e.proposed, a)
	if e.proposeErr != nil {
		return svc.ProposeResult{}, e.proposeErr
	}
	return svc.ProposeResult{Result: "executed", Risk: json.RawMessage(`{"passed":true,"mode":"paper"}`)}, nil
}

func (e *fakeExec) Call(context.Context, string, any) (json.RawMessage, error) {
	if e.callErr != nil {
		return nil, e.callErr
	}
	return json.RawMessage(`{"equity":"100","mode":"paper","limits":{"per_trade_usd":"20"}}`), nil
}

type fakeDecisions struct {
	mu    sync.Mutex
	saved []Decision
	risk  map[int64]json.RawMessage
}

func (d *fakeDecisions) SaveDecision(_ context.Context, dec Decision) (int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if dec.ID != 0 {
		d.saved[dec.ID-1] = dec
		return dec.ID, nil
	}
	d.saved = append(d.saved, dec)
	return int64(len(d.saved)), nil
}

func (d *fakeDecisions) SetRiskResult(_ context.Context, id int64, risk json.RawMessage) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.risk == nil {
		d.risk = map[int64]json.RawMessage{}
	}
	d.risk[id] = risk
	return nil
}

type recorder struct {
	mu       sync.Mutex
	types    []string
	payloads []map[string]any
}

func (r *recorder) publish(_ context.Context, eventType string, payload map[string]any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.types = append(r.types, eventType)
	r.payloads = append(r.payloads, payload)
}

type fakeCommittee struct {
	mu      sync.Mutex
	verdict string
	size    string
	summary string
	runs    int
	inputs  []committee.Input
	err     error
}

func (c *fakeCommittee) run(_ context.Context, in committee.Input) (committee.Result, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.runs++
	c.summary = "We added a small position after a sharp sell-off; downside is capped by a stop below support."
	c.inputs = append(c.inputs, in)
	if in.Progress != nil {
		in.Progress(committee.Step{Stage: committee.STAGE_ANALYSTS, Agent: "technical", Status: committee.STEP_DONE, Summary: "uptrend", Text: "**uptrend** in full"})
	}
	if c.err != nil {
		return committee.Result{}, c.err
	}
	return committee.Result{Verdict: committee.Verdict{Verdict: c.verdict, Confidence: 70, Stop: "0.08", Target: "0.12", SizeUSD: orDefault(c.size, "20"), Summary: c.summary}}, nil
}
