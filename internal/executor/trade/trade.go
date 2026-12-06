package trade

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"

	"github.com/snehendu098/herdr/internal/money"
)

type Mode string

const (
	Paper Mode = "paper"
	Live  Mode = "live"
)

func (m Mode) Valid() bool { return m == Paper || m == Live }

const (
	Swap        = "swap"
	LimitPlace  = "limit_place"
	LimitMove   = "limit_move"
	LimitCancel = "limit_cancel"
	StockSwap   = "stock_swap"
	StockLimit  = "stock_limit"
)

const (
	VenueSaucerSwap          = "saucerswap"
	VenueSaucerSwapOrderbook = "saucerswap_orderbook"
	VenueSodax               = "sodax"
	VenueHerdr               = "herdr"
)

const (
	Buy  = "buy"
	Sell = "sell"
)

const (
	USD_DECIMALS = 6
	MAX_DECIMALS = 18
	FORECAST_OFF = "off"
	BPS          = 10_000
)

var (
	ErrInvalidAction = errors.New("trade: invalid action")
	actionTypes      = []string{Swap, LimitPlace, LimitMove, LimitCancel, StockSwap, StockLimit}
	venues           = []string{VenueSaucerSwap, VenueSaucerSwapOrderbook, VenueSodax, VenueHerdr}
	stableAssets     = []string{"USDC", "bnUSD", "USDS", "hUSDC"}
	unitsPattern     = regexp.MustCompile(`^\d+$`)
	sourcePattern    = regexp.MustCompile(`^(committee|user|rule:(strategy:|monitor:)?[\w.-]+|agent:[\w.-]+)$`)
	pricePattern     = regexp.MustCompile(`^\d+(\.\d+)?$`)
)

type Action struct {
	Type         string `json:"type"`
	Venue        string `json:"venue"`
	AssetIn      string `json:"asset_in"`
	AssetOut     string `json:"asset_out"`
	Amount       string `json:"amount"`
	Decimals     uint8  `json:"decimals"`
	Price        string `json:"price,omitempty"`
	Stop         string `json:"stop,omitempty"`
	Target       string `json:"target,omitempty"`
	DecisionID   *int64 `json:"decision_id,omitempty"`
	Source       string `json:"source"`
	Mode         Mode   `json:"mode,omitempty"`
	OrderID      *int64 `json:"order_id,omitempty"`
	PUp          string `json:"p_up,omitempty"`
	Forecast     string `json:"forecast,omitempty"`
	CauseEventID *int64 `json:"cause_event_id,omitempty"`
	// SkipRisk is a human-only override: the manager executes despite the gate.
	SkipRisk bool `json:"skip_risk,omitempty"`
}

func (a Action) Validate() error {
	if err := a.validateShape(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidAction, err)
	}
	return nil
}

func (a Action) validateShape() error {
	switch {
	case !slices.Contains(actionTypes, a.Type):
		return fmt.Errorf("unknown type %q", a.Type)
	case !slices.Contains(venues, a.Venue):
		return fmt.Errorf("unknown venue %q", a.Venue)
	case !sourcePattern.MatchString(a.Source):
		return fmt.Errorf("bad source %q", a.Source)
	case a.Mode != "" && !a.Mode.Valid():
		return fmt.Errorf("bad mode %q", a.Mode)
	case a.Type == LimitCancel || a.Type == LimitMove:
		return a.validateOrderRef()
	}
	return a.validateTrade()
}

func (a Action) validateOrderRef() error {
	if a.OrderID == nil {
		return errors.New("order_id required")
	}
	if a.Type == LimitMove {
		return validPrice("price", a.Price)
	}
	return nil
}

func (a Action) validateTrade() error {
	switch {
	case a.AssetIn == "" || a.AssetOut == "" || a.AssetIn == a.AssetOut:
		return errors.New("asset_in and asset_out must differ")
	case a.Decimals > MAX_DECIMALS:
		return errors.New("decimals too large")
	case !unitsPattern.MatchString(a.Amount) || strings.TrimLeft(a.Amount, "0") == "":
		return errors.New("amount must be positive smallest units")
	case a.IsLimit():
		if err := validPrice("price", a.Price); err != nil {
			return err
		}
	}
	return a.validateOptionalPrices()
}

func (a Action) validateOptionalPrices() error {
	for name, value := range map[string]string{"price": a.Price, "stop": a.Stop, "target": a.Target} {
		if value == "" {
			continue
		}
		if err := validPrice(name, value); err != nil {
			return err
		}
	}
	if a.Forecast != "" && a.Forecast != FORECAST_OFF {
		return errors.New("forecast must be empty or off")
	}
	if a.PUp == "" {
		return nil
	}
	p, ok := new(big.Rat).SetString(a.PUp)
	if !ok || p.Sign() < 0 || p.Cmp(big.NewRat(1, 1)) > 0 {
		return errors.New("p_up must be within [0,1]")
	}
	return nil
}

func validPrice(name, value string) error {
	if _, err := ParsePrice(value); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func (a Action) IsStockType() bool { return a.Type == StockSwap || a.Type == StockLimit }

func (a Action) IsLimit() bool { return a.Type == LimitPlace || a.Type == StockLimit }

func (a Action) Side() string {
	if IsStable(a.AssetOut) {
		return Sell
	}
	return Buy
}

func (a Action) AmountIn() money.Amount {
	units, _ := new(big.Int).SetString(a.Amount, 10)
	if units == nil {
		units = new(big.Int)
	}
	return money.FromUnits(units, a.Decimals)
}

func (a Action) TradedAsset() string {
	if a.Side() == Buy {
		return a.AssetOut
	}
	return a.AssetIn
}

func IsStable(asset string) bool { return slices.Contains(stableAssets, asset) }

func Units(s string, decimals uint8) (money.Amount, error) {
	units, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return money.Amount{}, fmt.Errorf("%w: %q", money.ErrInvalidAmount, s)
	}
	return money.FromUnits(units, decimals), nil
}

func ParsePrice(s string) (*big.Rat, error) {
	if !pricePattern.MatchString(s) {
		return nil, fmt.Errorf("invalid price %q", s)
	}
	px, _ := new(big.Rat).SetString(s)
	if px.Sign() <= 0 {
		return nil, fmt.Errorf("price must be positive: %q", s)
	}
	return px, nil
}

// Truncates toward zero so valuations never overstate what we hold.
func ValueUSD(amount money.Amount, px *big.Rat) money.Amount {
	value := new(big.Rat).Mul(new(big.Rat).SetFrac(amount.Units(), pow10(amount.Decimals())), px)
	return money.FromUnits(scaleDown(value, USD_DECIMALS), USD_DECIMALS)
}

// NotionalUSD rounds up so caps are measured against the larger possible spend.
func NotionalUSD(amount money.Amount, px *big.Rat) money.Amount {
	value := new(big.Rat).Mul(new(big.Rat).SetFrac(amount.Units(), pow10(amount.Decimals())), px)
	return money.FromUnits(scaleUp(value, USD_DECIMALS), USD_DECIMALS)
}

// MinOut rounds up: the slippage floor never drops below the exact bps bound.
func MinOut(quoted *big.Int, slippageBps int64) *big.Int {
	scaled := new(big.Int).Mul(quoted, big.NewInt(BPS-slippageBps))
	return ceilDiv(scaled, big.NewInt(BPS))
}

func QtyForUSD(usd money.Amount, decimals uint8, px *big.Rat) money.Amount {
	qty := new(big.Rat).Quo(new(big.Rat).SetFrac(usd.Units(), pow10(usd.Decimals())), px)
	return money.FromUnits(scaleDown(qty, decimals), decimals)
}

func USD(s string) money.Amount { return money.MustParse(s, USD_DECIMALS) }

func RatOf(a money.Amount) *big.Rat { return new(big.Rat).SetFrac(a.Units(), pow10(a.Decimals())) }

func scaleDown(r *big.Rat, decimals uint8) *big.Int {
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(pow10(decimals)))
	return new(big.Int).Quo(scaled.Num(), scaled.Denom())
}

func scaleUp(r *big.Rat, decimals uint8) *big.Int {
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(pow10(decimals)))
	return ceilDiv(scaled.Num(), scaled.Denom())
}

func ceilDiv(n, d *big.Int) *big.Int {
	q, m := new(big.Int).QuoRem(n, d, new(big.Int))
	if m.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

func pow10(n uint8) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }
