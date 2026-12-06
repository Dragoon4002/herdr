package orchestrator

import (
	"errors"
	"slices"
	"testing"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/orchestrator/committee"
)

type pipelineHarness struct {
	p         *Pipeline
	exec      *fakeExec
	decisions *fakeDecisions
	events    *recorder
	progress  *recorder
	committee *fakeCommittee
	market    *fakeMarket
}

func newPipeline(verdict string, forecast fakeForecast) *pipelineHarness {
	h := &pipelineHarness{exec: &fakeExec{}, decisions: &fakeDecisions{}, events: &recorder{}, progress: &recorder{}, committee: &fakeCommittee{verdict: verdict}, market: newFakeMarket()}
	h.p = &Pipeline{
		Market: h.market, Forecast: forecast, Executor: h.exec, Decisions: h.decisions,
		Committee: h.committee.run, Publish: h.events.publish, Notify: h.progress.publish, Threshold: DEFAULT_P_UP_THRESHOLD,
	}
	return h
}

func TestCommitteeRunReservesDecisionAndStreamsProgress(t *testing.T) {
	h := newPipeline("Buy", fakeForecast{pUp: 0.8})
	out, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "user"})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.decisions.saved) != 1 || h.decisions.saved[0].Verdict != "Buy" {
		t.Fatalf("decisions %+v", h.decisions.saved)
	}
	stages := []string{}
	for i, typ := range h.progress.types {
		p := h.progress.payloads[i]
		if typ != events.CommitteeProgress || p["decision_id"] != out.DecisionID || p["asset"] != "hHBAR" {
			t.Fatalf("progress %s %+v", typ, p)
		}
		stages = append(stages, p["stage"].(string))
	}
	if !slices.Equal(stages, []string{STAGE_START, committee.STAGE_ANALYSTS, STAGE_VERDICT}) {
		t.Fatalf("stages %v", stages)
	}
	if got := h.progress.payloads[1]["text"]; got != "**uptrend** in full" {
		t.Fatalf("analyst text %v", got)
	}
}

func TestBareStockTickerRunsOnItsHToken(t *testing.T) {
	h := newPipeline("Hold", fakeForecast{pUp: 0.8})
	out, err := h.p.Run(t.Context(), Request{Asset: "NVDA", Kind: KindStock, Source: "user"})
	if err != nil || out.Asset != "hNVDA" {
		t.Fatalf("asset %q err %v", out.Asset, err)
	}
}

func TestBareCryptoTickerTradesOnItsHToken(t *testing.T) {
	h := newPipeline("Buy", fakeForecast{pUp: 0.8})
	if _, err := h.p.Run(t.Context(), Request{Asset: "ETH", Source: "user", Act: true}); err != nil {
		t.Fatal(err)
	}
	if a := h.exec.proposed[0]; a.Venue != FUND_VENUE || a.AssetOut != "hETH" {
		t.Fatalf("action %+v", a)
	}
}

func TestCommitteeFailureMarksDecisionFailed(t *testing.T) {
	h := newPipeline("Buy", fakeForecast{pUp: 0.8})
	h.committee.err = errors.New("groq down")
	if _, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "user"}); err == nil {
		t.Fatal("want error")
	}
	if len(h.decisions.saved) != 1 || h.decisions.saved[0].Verdict != VERDICT_FAILED {
		t.Fatalf("decisions %+v", h.decisions.saved)
	}
	last := h.progress.payloads[len(h.progress.payloads)-1]
	if last["stage"] != STAGE_FAILED || last["summary"] != "groq down" {
		t.Fatalf("last progress %+v", last)
	}
}

func TestFreshRequestBypassesCache(t *testing.T) {
	h := newPipeline("Hold", fakeForecast{pUp: 0.8})
	for range 2 {
		if _, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "user", Fresh: true}); err != nil {
			t.Fatal(err)
		}
	}
	if h.committee.runs != 2 {
		t.Fatalf("runs %d", h.committee.runs)
	}
}

func TestLowPUpSkipsCommittee(t *testing.T) {
	h := newPipeline("Buy", fakeForecast{pUp: 0.4})
	out, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "rule:1", Act: true})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Skipped || h.committee.runs != 0 || len(h.exec.proposed) != 0 {
		t.Fatalf("out %+v runs %d", out, h.committee.runs)
	}
	if h.decisions.saved[0].Verdict != VERDICT_SKIPPED {
		t.Fatalf("decision %+v", h.decisions.saved[0])
	}
}

func TestAskSkipsFilter(t *testing.T) {
	h := newPipeline("Hold", fakeForecast{pUp: 0.4})
	if _, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "user", SkipFilter: true}); err != nil {
		t.Fatal(err)
	}
	if h.committee.runs != 1 {
		t.Fatalf("runs %d", h.committee.runs)
	}
}

func TestBuyVerdictProposesFundPoolSwap(t *testing.T) {
	h := newPipeline("Buy", fakeForecast{pUp: 0.8})
	out, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "committee", Act: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.exec.proposed) != 1 {
		t.Fatalf("proposed %+v", h.exec.proposed)
	}
	a := h.exec.proposed[0]
	if a.Venue != FUND_VENUE || a.AssetIn != "hUSDC" || a.AssetOut != "hHBAR" || a.Amount != "20000000" || a.Decimals != 6 || a.DecisionID != out.DecisionID || a.Stop != "0.08" {
		t.Fatalf("action %+v", a)
	}
	if a.PUp != "0.8" || a.Forecast != "" {
		t.Fatalf("buy must carry p_up: %+v", a)
	}
	if h.decisions.risk[out.DecisionID] == nil || h.decisions.saved[0].InputsHash == "" {
		t.Fatalf("risk not stored: %+v", h.decisions)
	}
}

func TestProposalCarriesCauseEventID(t *testing.T) {
	h := newPipeline("Buy", fakeForecast{pUp: 0.8})
	if _, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "rule:1", Act: true, CauseEventID: 9}); err != nil {
		t.Fatal(err)
	}
	if h.exec.proposed[0].CauseEventID != 9 {
		t.Fatalf("action %+v", h.exec.proposed[0])
	}
}

func TestSellVerdictSizesInAssetUnits(t *testing.T) {
	h := newPipeline("Sell", fakeForecast{pUp: 0.8})
	if _, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "committee", Act: true}); err != nil {
		t.Fatal(err)
	}
	a := h.exec.proposed[0]
	if a.Venue != FUND_VENUE || a.AssetIn != "hHBAR" || a.AssetOut != "hUSDC" || a.Decimals != HTOKEN_DECIMALS || a.Amount == "" {
		t.Fatalf("action %+v", a)
	}
}

func TestHoldNeverProposes(t *testing.T) {
	h := newPipeline("Hold", fakeForecast{pUp: 0.8})
	if _, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "committee", Act: true}); err != nil {
		t.Fatal(err)
	}
	if len(h.exec.proposed) != 0 {
		t.Fatalf("proposed %+v", h.exec.proposed)
	}
}

func TestForecastFailureUsesATRStopAndEmitsEvent(t *testing.T) {
	h := newPipeline("Buy", fakeForecast{err: errForecastDown})
	if _, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "committee", Act: true}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(h.events.types, events.ForecastUnavailable) || h.committee.runs != 1 {
		t.Fatalf("events %v runs %d", h.events.types, h.committee.runs)
	}
	if stop := h.exec.proposed[0].Stop; stop == "0.08" || stop == "" {
		t.Fatalf("stop %q should be ATR-based", stop)
	}
	if a := h.exec.proposed[0]; a.Forecast != "" || a.PUp != "" {
		t.Fatalf("unavailable forecast must not claim off or p_up: %+v", a)
	}
}

func TestForecastOffDisablesFilterWithoutEvent(t *testing.T) {
	h := newPipeline("Buy", fakeForecast{err: ErrForecastOff})
	if _, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "committee", Act: true}); err != nil {
		t.Fatal(err)
	}
	if len(h.events.types) != 0 || h.committee.runs != 1 || h.exec.proposed[0].Stop == "0.08" {
		t.Fatalf("events %v runs %d action %+v", h.events.types, h.committee.runs, h.exec.proposed)
	}
	if a := h.exec.proposed[0]; a.Forecast != FORECAST_OFF || a.PUp != "" {
		t.Fatalf("forecast off must be declared: %+v", a)
	}
}

func TestCommitteeResultIsCachedPerCandleAndNews(t *testing.T) {
	h := newPipeline("Hold", fakeForecast{pUp: 0.8})
	for range 2 {
		if _, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "committee"}); err != nil {
			t.Fatal(err)
		}
	}
	if h.committee.runs != 1 {
		t.Fatalf("runs %d", h.committee.runs)
	}
	h.market.news = append(h.market.news, svcNews("n2"))
	if _, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "committee"}); err != nil {
		t.Fatal(err)
	}
	if h.committee.runs != 2 {
		t.Fatalf("new news should bust cache, runs %d", h.committee.runs)
	}
}

func TestCacheSeparatesActAndSkipFilter(t *testing.T) {
	h := newPipeline("Buy", fakeForecast{pUp: 0.8})
	_, _ = h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "user", SkipFilter: true})
	out, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "rule:1", Act: true})
	if err != nil {
		t.Fatal(err)
	}
	if out.Cached || len(h.exec.proposed) != 1 {
		t.Fatalf("act run served from non-act cache: cached %v proposed %d", out.Cached, len(h.exec.proposed))
	}
}

func TestFailedProposalIsNotCached(t *testing.T) {
	h := newPipeline("Buy", fakeForecast{pUp: 0.8})
	h.exec.proposeErr = errForecastDown
	_, _ = h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "rule:1", Act: true})
	h.exec.proposeErr = nil
	out, _ := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "rule:1", Act: true})
	if out.Cached || out.Proposal == nil || h.committee.runs != 2 {
		t.Fatalf("retry served stale failure: %+v runs %d", out, h.committee.runs)
	}
}

func TestUnknownPortfolioForcesSellToHold(t *testing.T) {
	h := newPipeline("Sell", fakeForecast{pUp: 0.8})
	h.exec.callErr = errForecastDown
	out, err := h.p.Run(t.Context(), Request{Asset: "HBAR", Source: "rule:1", Act: true})
	if err != nil {
		t.Fatal(err)
	}
	if h.committee.inputs[0].Portfolio != PORTFOLIO_UNAVAILABLE {
		t.Fatalf("portfolio %q", h.committee.inputs[0].Portfolio)
	}
	if out.Verdict.Verdict != "Hold" || len(h.exec.proposed) != 0 {
		t.Fatalf("sell without positions: %+v proposed %d", out.Verdict, len(h.exec.proposed))
	}
}
