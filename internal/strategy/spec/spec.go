package spec

import (
	"encoding/json"
	"fmt"
	"time"
)

const (
	SizingRiskPct = "risk_pct"
	SizingFixed   = "fixed"

	// Every bar, in backtest and live alike, is evaluated on this many trailing closed bars.
	WINDOW_BARS = 300
	// Seeded EMAs and Wilder averages need ~3x their period before values settle.
	WARMUP_MULTIPLE = 3
	MAX_BARS        = 20_000
)

// First line of each multi-output indicator is the one a bare name refers to.
var IndicatorLines = map[string][]string{
	"macd":      {"macd", "signal", "hist"},
	"bollinger": {"middle", "upper", "lower"},
}

var TIMEFRAMES = map[string]time.Duration{
	"1m": time.Minute, "5m": 5 * time.Minute, "15m": 15 * time.Minute,
	"1h": time.Hour, "4h": 4 * time.Hour, "1d": 24 * time.Hour,
}

var PriceFields = []string{"open", "high", "low", "close", "volume"}

type Spec struct {
	Assets           []string             `json:"assets"`
	Venue            string               `json:"venue"`
	Timeframe        string               `json:"timeframe"`
	Indicators       map[string]Indicator `json:"indicators"`
	Entry            Rule                 `json:"entry"`
	Exit             Exit                 `json:"exit"`
	Sizing           Sizing               `json:"sizing"`
	Filters          Filters              `json:"filters"`
	RequireCommittee bool                 `json:"require_committee"`
}

type Indicator struct {
	Type   string             `json:"type"`
	Params map[string]float64 `json:"params"`
}

type Rule struct {
	All []Condition `json:"all,omitempty"`
	Any []Condition `json:"any,omitempty"`
}

type Exit struct {
	Rule
	Stop   *float64 `json:"stop,omitempty"`
	Target *float64 `json:"target,omitempty"`
}

type Sizing struct {
	Type  string  `json:"type"`
	Value float64 `json:"value"`
}

type Filters struct {
	ForecastPUpGte *float64 `json:"forecast_p_up_gte,omitempty"`
}

type Condition struct {
	Op          string
	Left, Right Operand
}

type Operand struct {
	Ref   string
	Value float64
}

func (o Operand) IsRef() bool { return o.Ref != "" }

func (c *Condition) UnmarshalJSON(b []byte) error {
	var raw map[string][2]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	if len(raw) != 1 {
		return fmt.Errorf("condition needs exactly one operator, got %d", len(raw))
	}
	for op, pair := range raw {
		c.Op = op
		if err := c.Left.UnmarshalJSON(pair[0]); err != nil {
			return err
		}
		return c.Right.UnmarshalJSON(pair[1])
	}
	return nil
}

func (c Condition) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string][2]Operand{c.Op: {c.Left, c.Right}})
}

func (o *Operand) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &o.Ref); err == nil {
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}

func (o Operand) MarshalJSON() ([]byte, error) {
	if o.IsRef() {
		return json.Marshal(o.Ref)
	}
	return json.Marshal(o.Value)
}
