package monitor

import (
	"encoding/json"
	"errors"
	"time"
)

const (
	OpLt = "lt"
	OpGt = "gt"

	StatusArmed    = "armed"
	StatusFired    = "fired"
	StatusDisabled = "disabled"

	MAX_BAND_PCT = 50
	PERCENT      = 100.0
)

type Condition struct {
	Asset   string  `json:"asset"`
	Venue   string  `json:"venue,omitempty"`
	Op      string  `json:"op"`
	Price   float64 `json:"price"`
	BandPct float64 `json:"band_pct"`
}

type Monitor struct {
	ID        int64           `json:"id"`
	Condition Condition       `json:"condition"`
	Action    json.RawMessage `json:"action"`
	Cooldown  time.Duration   `json:"-"`
	Status    string          `json:"status"`
	LastFired *time.Time      `json:"last_fired"`
}

func (c Condition) Validate() error {
	switch {
	case c.Asset == "":
		return errors.New("condition.asset is required")
	case c.Op != OpLt && c.Op != OpGt:
		return errors.New("condition.op must be lt|gt")
	case c.Price <= 0:
		return errors.New("condition.price must be positive")
	case c.BandPct < 0 || c.BandPct > MAX_BAND_PCT:
		return errors.New("condition.band_pct must be within [0, 50]")
	}
	return nil
}

func (c Condition) holds(px float64) bool {
	if c.Op == OpLt {
		return px < c.Price
	}
	return px > c.Price
}

// Re-arm only once price moves past the band on the far side, so flapping around the threshold fires once.
func (c Condition) cleared(px float64) bool {
	band := c.Price * c.BandPct / PERCENT
	if c.Op == OpLt {
		return px >= c.Price+band
	}
	return px <= c.Price-band
}

// Observe advances armed -> fired -> armed and reports whether this tick fires.
func (m *Monitor) Observe(px float64, now time.Time) bool {
	switch m.Status {
	case StatusFired:
		if m.Condition.cleared(px) {
			m.Status = StatusArmed
		}
		return false
	case StatusArmed:
		if !m.Condition.holds(px) || m.coolingDown(now) {
			return false
		}
		m.Status, m.LastFired = StatusFired, &now
		return true
	}
	return false
}

func (m *Monitor) coolingDown(now time.Time) bool {
	return m.LastFired != nil && now.Sub(*m.LastFired) < m.Cooldown
}
