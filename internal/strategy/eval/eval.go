package eval

import (
	"math"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/spec"
)

const (
	Buy  = "buy"
	Sell = "sell"
	Hold = "hold"
)

type Candle struct {
	TS     time.Time `json:"ts"`
	Open   float64   `json:"o"`
	High   float64   `json:"h"`
	Low    float64   `json:"l"`
	Close  float64   `json:"c"`
	Volume float64   `json:"v"`
}

type Signal struct {
	Action string   `json:"signal"`
	Stop   *float64 `json:"stop,omitempty"`
	Target *float64 `json:"target,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

// Signals returns one signal per bar; indicators are causal, so bar i depends only on bars <= i.
func Signals(s spec.Spec, candles []Candle) []Signal {
	series := computeSeries(s.Indicators, candles)
	out := make([]Signal, len(candles))
	for i := range candles {
		out[i] = signalAt(s, series, i)
	}
	return out
}

func Latest(s spec.Spec, closed []Candle) Signal {
	if len(closed) == 0 {
		return Signal{Action: Hold}
	}
	return Signals(s, closed)[len(closed)-1]
}

func signalAt(s spec.Spec, series map[string][]float64, i int) Signal {
	if ruleHolds(s.Entry, series, i) {
		return Signal{Action: Buy, Stop: s.Exit.Stop, Target: s.Exit.Target}
	}
	if ruleHolds(s.Exit.Rule, series, i) {
		return Signal{Action: Sell}
	}
	return Signal{Action: Hold}
}

func ruleHolds(r spec.Rule, series map[string][]float64, i int) bool {
	for _, c := range r.All {
		if !conditionHolds(c, series, i) {
			return false
		}
	}
	if len(r.All) > 0 {
		return true
	}
	for _, c := range r.Any {
		if conditionHolds(c, series, i) {
			return true
		}
	}
	return false
}

// NaN compares false, so warmup bars never trigger a condition.
func conditionHolds(c spec.Condition, series map[string][]float64, i int) bool {
	left, right := operandAt(c.Left, series, i), operandAt(c.Right, series, i)
	switch c.Op {
	case "lt":
		return left < right
	case "lte":
		return left <= right
	case "gt":
		return left > right
	case "gte":
		return left >= right
	}
	if i == 0 {
		return false
	}
	prevLeft, prevRight := operandAt(c.Left, series, i-1), operandAt(c.Right, series, i-1)
	if c.Op == "cross_above" {
		return prevLeft <= prevRight && left > right
	}
	return prevLeft >= prevRight && left < right
}

func operandAt(o spec.Operand, series map[string][]float64, i int) float64 {
	if !o.IsRef() {
		return o.Value
	}
	values, ok := series[o.Ref]
	if !ok {
		return math.NaN()
	}
	return values[i]
}
