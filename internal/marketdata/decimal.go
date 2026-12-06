package marketdata

import (
	"math/big"
	"strings"
)

const MAX_PX_DECIMALS = 18

func decimalString(r *big.Rat) string {
	s := r.FloatString(MAX_PX_DECIMALS)
	if !strings.Contains(s, ".") {
		return s
	}
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

func scaleDecimal(value string, factor int64) (string, bool) {
	r, ok := new(big.Rat).SetString(value)
	if !ok {
		return "", false
	}
	return decimalString(r.Mul(r, big.NewRat(factor, 1))), true
}

func positiveDecimal(value string) (string, bool) {
	r, ok := new(big.Rat).SetString(value)
	if !ok || r.Sign() <= 0 {
		return "", false
	}
	return decimalString(r), true
}
