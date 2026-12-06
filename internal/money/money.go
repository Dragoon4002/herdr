package money

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

const BPS_DENOMINATOR = 10_000

var (
	ErrInvalidAmount    = errors.New("money: invalid amount")
	ErrTooManyDecimals  = errors.New("money: more decimals than token allows")
	ErrDecimalsMismatch = errors.New("money: decimals mismatch")
	decimalPattern      = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
)

type Amount struct {
	units    *big.Int
	decimals uint8
}

func Parse(s string, decimals uint8) (Amount, error) {
	if !decimalPattern.MatchString(s) {
		return Amount{}, fmt.Errorf("%w: %q", ErrInvalidAmount, s)
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > int(decimals) {
		return Amount{}, fmt.Errorf("%w: %q has %d, max %d", ErrTooManyDecimals, s, len(frac), decimals)
	}
	digits := whole + frac + strings.Repeat("0", int(decimals)-len(frac))
	units, _ := new(big.Int).SetString(digits, 10)
	return Amount{units: units, decimals: decimals}, nil
}

func MustParse(s string, decimals uint8) Amount {
	a, err := Parse(s, decimals)
	if err != nil {
		panic(err)
	}
	return a
}

func FromUnits(units *big.Int, decimals uint8) Amount {
	return Amount{units: new(big.Int).Set(units), decimals: decimals}
}

func (a Amount) Units() *big.Int { return new(big.Int).Set(a.value()) }

func (a Amount) Decimals() uint8 { return a.decimals }

func (a Amount) IsNegative() bool { return a.value().Sign() < 0 }

func (a Amount) Cmp(b Amount) int { return a.value().Cmp(b.value()) }

func (a Amount) Add(b Amount) (Amount, error) {
	if a.decimals != b.decimals {
		return Amount{}, ErrDecimalsMismatch
	}
	return Amount{units: new(big.Int).Add(a.value(), b.value()), decimals: a.decimals}, nil
}

func (a Amount) Sub(b Amount) (Amount, error) {
	if a.decimals != b.decimals {
		return Amount{}, ErrDecimalsMismatch
	}
	return Amount{units: new(big.Int).Sub(a.value(), b.value()), decimals: a.decimals}, nil
}

// Quo truncates toward zero so a percentage never rounds a limit upward.
func (a Amount) MulBps(bps int64) Amount {
	scaled := new(big.Int).Mul(a.value(), big.NewInt(bps))
	return Amount{units: scaled.Quo(scaled, big.NewInt(BPS_DENOMINATOR)), decimals: a.decimals}
}

func (a Amount) String() string {
	abs := new(big.Int).Abs(a.value()).String()
	if pad := int(a.decimals) + 1 - len(abs); pad > 0 {
		abs = strings.Repeat("0", pad) + abs
	}
	split := len(abs) - int(a.decimals)
	whole, frac := abs[:split], strings.TrimRight(abs[split:], "0")
	sign := ""
	if a.IsNegative() {
		sign = "-"
	}
	if frac == "" {
		return sign + whole
	}
	return sign + whole + "." + frac
}

func (a Amount) value() *big.Int {
	if a.units == nil {
		return new(big.Int)
	}
	return a.units
}
