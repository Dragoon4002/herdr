package policy

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"time"

	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/money"
)

const (
	RiskPerTradeBps     = "risk_per_trade_bps"
	MaxPositionBps      = "max_position_bps"
	PerTradeUSD         = "per_trade_usd"
	PerDayUSD           = "per_day_usd"
	DrawdownKillBps     = "drawdown_kill_bps"
	ApprovalAboveUSD    = "approval_above_usd"
	SlippageBps         = "slippage_bps"
	OracleDeviationBps  = "oracle_deviation_bps"
	ForecastPUpMin      = "forecast_p_up_min"
	CooldownSec         = "cooldown_sec"
	ApprovalTTLSec      = "approval_ttl_sec"
	ChaseMaxMoves       = "chase_max_moves"
	ChaseMaxDistanceBps = "chase_max_distance_bps"
)

const (
	MAX_BPS        = 10_000
	MAX_SECONDS    = 7 * 24 * 3600
	MAX_CHASE_MOVE = 100
)

type Direction int

const (
	Same Direction = iota
	Tighten
	Loosen
)

var ErrInvalidLimit = errors.New("policy: invalid limit")

type kind int

const (
	kindBps kind = iota
	kindUSD
	kindProbability
	kindSeconds
	kindCount
)

type spec struct {
	def             string
	kind            kind
	higherIsTighter bool
}

var specs = map[string]spec{
	RiskPerTradeBps:     {"100", kindBps, false},
	MaxPositionBps:      {"2000", kindBps, false},
	PerTradeUSD:         {"20", kindUSD, false},
	PerDayUSD:           {"50", kindUSD, false},
	DrawdownKillBps:     {"1000", kindBps, false},
	ApprovalAboveUSD:    {"20", kindUSD, false},
	SlippageBps:         {"100", kindBps, false},
	OracleDeviationBps:  {"200", kindBps, false},
	ForecastPUpMin:      {"0.70", kindProbability, true},
	CooldownSec:         {"1800", kindSeconds, true},
	ApprovalTTLSec:      {"900", kindSeconds, false},
	ChaseMaxMoves:       {"3", kindCount, false},
	ChaseMaxDistanceBps: {"300", kindBps, false},
}

type Values map[string]string

type Limits struct {
	RiskPerTradeBps     int64
	MaxPositionBps      int64
	PerTradeUSD         money.Amount
	PerDayUSD           money.Amount
	DrawdownKillBps     int64
	ApprovalAboveUSD    money.Amount
	SlippageBps         int64
	OracleDeviationBps  int64
	ForecastPUpMin      *big.Rat
	Cooldown            time.Duration
	ApprovalTTL         time.Duration
	ChaseMaxMoves       int64
	ChaseMaxDistanceBps int64
}

func Defaults() Values {
	values := Values{}
	for key, s := range specs {
		values[key] = s.def
	}
	return values
}

func ValidateChange(key, value string) error {
	s, ok := specs[key]
	if !ok {
		return fmt.Errorf("%w: unknown key %q", ErrInvalidLimit, key)
	}
	if _, err := s.number(value); err != nil {
		return fmt.Errorf("%w: %s=%q: %v", ErrInvalidLimit, key, value, err)
	}
	return nil
}

func Classify(key, old, new string) (Direction, error) {
	s, ok := specs[key]
	if !ok {
		return Same, fmt.Errorf("%w: unknown key %q", ErrInvalidLimit, key)
	}
	oldN, errOld := s.number(old)
	newN, errNew := s.number(new)
	if err := errors.Join(errOld, errNew); err != nil {
		return Same, fmt.Errorf("%w: %v", ErrInvalidLimit, err)
	}
	cmp := newN.Cmp(oldN)
	if s.higherIsTighter {
		cmp = -cmp
	}
	return directionOf(cmp), nil
}

func directionOf(cmp int) Direction {
	switch {
	case cmp < 0:
		return Tighten
	case cmp > 0:
		return Loosen
	}
	return Same
}

func (s spec) number(value string) (*big.Rat, error) {
	switch s.kind {
	case kindUSD:
		return parseUSD(value)
	case kindProbability:
		return parseProbability(value)
	}
	return parseInt(value, s.maxInt())
}

func (s spec) maxInt() int64 {
	switch s.kind {
	case kindBps:
		return MAX_BPS
	case kindSeconds:
		return MAX_SECONDS
	}
	return MAX_CHASE_MOVE
}

func parseUSD(value string) (*big.Rat, error) {
	amount, err := money.Parse(value, trade.USD_DECIMALS)
	if err != nil || amount.IsNegative() {
		return nil, errors.New("want non-negative dollars")
	}
	return trade.RatOf(amount), nil
}

func parseProbability(value string) (*big.Rat, error) {
	p, ok := new(big.Rat).SetString(value)
	if !ok || p.Sign() < 0 || p.Cmp(big.NewRat(1, 1)) > 0 {
		return nil, errors.New("want probability in [0,1]")
	}
	return p, nil
}

func parseInt(value string, max int64) (*big.Rat, error) {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 0 || n > max {
		return nil, fmt.Errorf("want integer in [0,%d]", max)
	}
	return big.NewRat(n, 1), nil
}

func validateValues(values Values) error {
	for key := range specs {
		if err := ValidateChange(key, values[key]); err != nil {
			return err
		}
	}
	return nil
}

func Parse(values Values) (Limits, error) {
	if err := validateValues(values); err != nil {
		return Limits{}, err
	}
	p, _ := parseProbability(values[ForecastPUpMin])
	return Limits{
		RiskPerTradeBps:     intOf(values, RiskPerTradeBps),
		MaxPositionBps:      intOf(values, MaxPositionBps),
		PerTradeUSD:         trade.USD(values[PerTradeUSD]),
		PerDayUSD:           trade.USD(values[PerDayUSD]),
		DrawdownKillBps:     intOf(values, DrawdownKillBps),
		ApprovalAboveUSD:    trade.USD(values[ApprovalAboveUSD]),
		SlippageBps:         intOf(values, SlippageBps),
		OracleDeviationBps:  intOf(values, OracleDeviationBps),
		ForecastPUpMin:      p,
		Cooldown:            time.Duration(intOf(values, CooldownSec)) * time.Second,
		ApprovalTTL:         time.Duration(intOf(values, ApprovalTTLSec)) * time.Second,
		ChaseMaxMoves:       intOf(values, ChaseMaxMoves),
		ChaseMaxDistanceBps: intOf(values, ChaseMaxDistanceBps),
	}, nil
}

func intOf(values Values, key string) int64 {
	n, _ := strconv.ParseInt(values[key], 10, 64)
	return n
}
