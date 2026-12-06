package fund

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const USD_DECIMALS = 8

// Rescale moves an amount between decimal precisions, truncating so we never spend more than asked.
func Rescale(units *big.Int, from, to uint8) *big.Int {
	switch {
	case from == to:
		return new(big.Int).Set(units)
	case from < to:
		return new(big.Int).Mul(units, pow10(to-from))
	}
	return new(big.Int).Quo(units, pow10(from-to))
}

func DecisionID(id string) common.Hash {
	return crypto.Keccak256Hash([]byte(id))
}

func pow10(n uint8) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}
