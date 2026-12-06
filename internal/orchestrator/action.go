package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/snehendu098/herdr/internal/money"
	"github.com/snehendu098/herdr/internal/orchestrator/committee"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

const (
	USDC_DECIMALS    = 6
	DEFAULT_DECIMALS = 8

	TRIGGER_MANUAL_ORDER = "manual_order"
	MANUAL_RATIONALE     = "Manager order"
)

var MANUAL_SIDES = map[string]string{"buy": "Buy", "sell": "Sell"}

type ManualOrder struct {
	Asset  string  `json:"asset" jsonschema:"fund asset, e.g. hETH or ETH"`
	Side   string  `json:"side" jsonschema:"buy or sell"`
	USD    float64 `json:"usd" jsonschema:"order size in USD (hUSDC)"`
	Reason string  `json:"reason,omitempty" jsonschema:"the manager's reason, in their words"`
}

// Order books a manager's explicit trade as an executable decision with no committee; nothing trades until a human clicks Execute.
func (p *Pipeline) Order(ctx context.Context, o ManualOrder) (Outcome, error) {
	asset, verdict := fundAsset(o.Asset), MANUAL_SIDES[strings.ToLower(o.Side)]
	switch {
	case !isHToken(asset):
		return Outcome{}, fmt.Errorf("orchestrator: %q is not a fund asset", o.Asset)
	case verdict == "":
		return Outcome{}, fmt.Errorf("orchestrator: side must be buy or sell, got %q", o.Side)
	case !(o.USD > 0):
		return Outcome{}, fmt.Errorf("orchestrator: usd must be positive, got %v", o.USD)
	}
	candles, err := p.Market.History(ctx, asset, SNAPSHOT_TF, time.Now().Add(-SNAPSHOT_LOOKBACK), time.Time{})
	if err != nil {
		return Outcome{}, err
	}
	if len(candles) == 0 {
		return Outcome{}, errNoCandles
	}
	snap := Snapshot{Asset: asset, Kind: kindOf(asset, ""), Candles: candles}
	action := hTokenAction(verdict, asset, o.USD, snap.lastClose())
	// The gate requires a stop on buys; the manager gave none, so use the same 2xATR fallback as a forecast outage.
	action.Source, action.Stop = SOURCE_USER, snap.atrStop()
	rationale := MANUAL_RATIONALE
	if o.Reason != "" {
		rationale += ": " + o.Reason
	}
	v := committee.Verdict{Verdict: verdict, Stop: action.Stop, SizeUSD: strconv.FormatFloat(o.USD, 'f', -1, 64), Rationale: rationale}
	trigger, _ := json.Marshal(map[string]any{"type": TRIGGER_MANUAL_ORDER, "source": SOURCE_USER, "asset": asset, "side": verdict, "usd": o.USD})
	id, err := p.Decisions.SaveDecision(ctx, Decision{Trigger: trigger, Source: SOURCE_USER, Asset: asset, InputsHash: snap.hash(),
		Verdict: verdict, Reports: map[string]any{"pm": v, "order": o}, Action: action})
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{DecisionID: id, Asset: asset, Verdict: v, Action: action, Mode: p.mode(ctx), Note: p.capNote(ctx, o.USD)}, nil
}

// capNote reads limits only to warn; the executor's gate stays the one that enforces them.
func (p *Pipeline) capNote(ctx context.Context, usd float64) string {
	raw, err := p.Executor.Call(ctx, svc.ToolLimitsGet, map[string]any{})
	var l struct {
		Limits struct {
			PerTradeUSD string `json:"per_trade_usd"`
		} `json:"limits"`
	}
	if err != nil || json.Unmarshal(raw, &l) != nil {
		return ""
	}
	limit := parseFloat(l.Limits.PerTradeUSD)
	if limit <= 0 || usd <= limit {
		return ""
	}
	return fmt.Sprintf("$%s exceeds your $%s per-trade cap; the risk gate will deny it. Raise the cap in Limits or reduce the size.",
		strconv.FormatFloat(usd, 'f', -1, 64), l.Limits.PerTradeUSD)
}

func (p *Pipeline) mode(ctx context.Context) string {
	raw, err := p.Executor.Call(ctx, svc.ToolModeGet, map[string]any{})
	var m struct {
		Mode string `json:"mode"`
	}
	if err != nil || json.Unmarshal(raw, &m) != nil {
		return ""
	}
	return m.Mode
}

func isBuy(verdict string) bool  { return verdict == "Buy" || verdict == "Overweight" }
func isSell(verdict string) bool { return verdict == "Sell" || verdict == "Underweight" }

// actionFor maps a PM verdict to an executor Action sized by the fund mandate; nil means nothing to propose.
func (p *Pipeline) actionFor(ctx context.Context, v committee.Verdict, s Snapshot, fund fundState, px float64) *svc.Action {
	if !isBuy(v.Verdict) && !isSell(v.Verdict) {
		return nil
	}
	usd := fund.size(s.Asset, v.Verdict, parseFloat(v.SizeUSD))
	if usd <= 0 || px <= 0 {
		return nil
	}
	if isHToken(s.Asset) {
		return hTokenAction(v.Verdict, s.Asset, usd, px)
	}
	return p.legacyAction(ctx, v.Verdict, s, usd, px)
}

// hTokenAction trades against hUSDC on the Herdr venue, which fills at the oracle price.
func hTokenAction(verdict, asset string, usd, px float64) *svc.Action {
	a := &svc.Action{Type: "swap", Venue: FUND_VENUE, Source: SOURCE_COMMITTEE}
	if isBuy(verdict) {
		a.AssetIn, a.AssetOut, a.Decimals, a.Amount = FUND_CASH, asset, FUND_CASH_DECIMALS, units(usd, FUND_CASH_DECIMALS)
		return a
	}
	a.AssetIn, a.AssetOut, a.Decimals, a.Amount = asset, FUND_CASH, HTOKEN_DECIMALS, units(usd/px, HTOKEN_DECIMALS)
	return a
}

func (p *Pipeline) legacyAction(ctx context.Context, verdict string, s Snapshot, usd, px float64) *svc.Action {
	a := &svc.Action{Type: "swap", Venue: "saucerswap", Source: SOURCE_COMMITTEE}
	if s.Kind == KindStock {
		a.Type, a.Venue = "stock_swap", "sodax"
	}
	if isBuy(verdict) {
		a.AssetIn, a.AssetOut, a.Decimals, a.Amount = QUOTE_ASSET, s.Asset, USDC_DECIMALS, units(usd, USDC_DECIMALS)
		return a
	}
	decimals := p.decimals(ctx, s.Asset)
	a.AssetIn, a.AssetOut, a.Decimals, a.Amount = s.Asset, QUOTE_ASSET, decimals, units(usd/px, decimals)
	return a
}

func units(amount float64, decimals int) string {
	parsed, err := money.Parse(strconv.FormatFloat(amount, 'f', decimals, 64), uint8(decimals))
	if err != nil {
		return ""
	}
	return parsed.Units().String()
}

func (p *Pipeline) decimals(ctx context.Context, asset string) int {
	raw := p.optional(ctx, "/sodax/tokens", nil)
	var catalog struct {
		Tokens []struct {
			Symbol   string `json:"symbol"`
			Decimals int    `json:"decimals"`
		} `json:"tokens"`
	}
	if json.Unmarshal(raw, &catalog) != nil {
		return DEFAULT_DECIMALS
	}
	for _, t := range catalog.Tokens {
		if t.Symbol == asset {
			return t.Decimals
		}
	}
	return DEFAULT_DECIMALS
}
