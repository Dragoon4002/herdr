package backtest

import (
	"time"

	"github.com/snehendu098/herdr/internal/strategy/eval"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

const (
	ExitSignal = "signal"
	ExitStop   = "stop"
	ExitTarget = "target"
	ExitEnd    = "end"

	PERCENT = 100.0
	BPS     = 10_000.0
)

type Config struct {
	InitialEquity float64
	FeeBps        float64
	Sizing        spec.Sizing
}

type Trade struct {
	EntryTS time.Time `json:"entry_ts"`
	ExitTS  time.Time `json:"exit_ts"`
	EntryPx float64   `json:"entry_px"`
	ExitPx  float64   `json:"exit_px"`
	Qty     float64   `json:"qty"`
	PnL     float64   `json:"pnl"`
	Reason  string    `json:"reason"`
}

type EquityPoint struct {
	TS    time.Time
	Value float64
}

type Result struct {
	Trades []Trade
	Equity []EquityPoint
}

type position struct {
	qty, cost, stopPx, targetPx float64
	trade                       Trade
}

// sim is the backtest SimExecutor: long-only; a signal on bar i fills at bar i+1's open, stops and targets fill intrabar.
type sim struct {
	cfg     Config
	cash    float64
	pos     *position
	pending string
	stop    *float64
	target  *float64
	result  Result
}

func Simulate(candles []eval.Candle, signals []eval.Signal, cfg Config) Result {
	s := &sim{cfg: cfg, cash: cfg.InitialEquity}
	for i, bar := range candles {
		s.fillPending(bar)
		s.checkStops(bar)
		s.result.Equity = append(s.result.Equity, EquityPoint{TS: bar.TS, Value: s.equity(bar.Close)})
		s.queue(signals[i])
	}
	if s.pos != nil {
		last := candles[len(candles)-1]
		s.exit(last.TS, last.Close, ExitEnd)
	}
	return s.result
}

func (s *sim) queue(sig eval.Signal) {
	s.pending = sig.Action
	if sig.Action == eval.Buy {
		s.stop, s.target = sig.Stop, sig.Target
	}
}

func (s *sim) fillPending(bar eval.Candle) {
	switch {
	case s.pending == eval.Buy && s.pos == nil:
		s.enter(bar)
	case s.pending == eval.Sell && s.pos != nil:
		s.exit(bar.TS, bar.Open, ExitSignal)
	}
	s.pending = eval.Hold
}

func (s *sim) enter(bar eval.Candle) {
	fee := s.cfg.FeeBps / BPS
	notional := min(s.notional(), s.cash/(1+fee))
	if notional <= 0 {
		return
	}
	cost := notional * (1 + fee)
	s.cash -= cost
	s.pos = &position{qty: notional / bar.Open, cost: cost, trade: Trade{EntryTS: bar.TS, EntryPx: bar.Open}}
	if s.stop != nil {
		s.pos.stopPx = bar.Open * (1 - *s.stop/PERCENT)
	}
	if s.target != nil {
		s.pos.targetPx = bar.Open * (1 + *s.target/PERCENT)
	}
}

func (s *sim) notional() float64 {
	if s.cfg.Sizing.Type == spec.SizingFixed {
		return s.cfg.Sizing.Value
	}
	risked := s.cash * s.cfg.Sizing.Value / PERCENT
	if s.stop == nil {
		return risked
	}
	return risked / (*s.stop / PERCENT)
}

// Stop is checked before target: with only OHLC we cannot know which came first, so assume the worse.
func (s *sim) checkStops(bar eval.Candle) {
	if s.pos == nil {
		return
	}
	if s.pos.stopPx > 0 && bar.Low <= s.pos.stopPx {
		s.exit(bar.TS, min(bar.Open, s.pos.stopPx), ExitStop)
		return
	}
	if s.pos.targetPx > 0 && bar.High >= s.pos.targetPx {
		s.exit(bar.TS, max(bar.Open, s.pos.targetPx), ExitTarget)
	}
}

func (s *sim) exit(ts time.Time, px float64, reason string) {
	proceeds := s.pos.qty * px * (1 - s.cfg.FeeBps/BPS)
	s.cash += proceeds
	tr := s.pos.trade
	tr.ExitTS, tr.ExitPx, tr.Qty, tr.PnL, tr.Reason = ts, px, s.pos.qty, proceeds-s.pos.cost, reason
	s.result.Trades = append(s.result.Trades, tr)
	s.pos = nil
}

func (s *sim) equity(px float64) float64 {
	if s.pos == nil {
		return s.cash
	}
	return s.cash + s.pos.qty*px
}
