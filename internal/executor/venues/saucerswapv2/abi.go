package saucerswapv2

import (
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// Subset of SaucerSwap V2 SwapRouter / QuoterV2 (Uniswap v3 periphery fork) plus ERC-20 facade of HTS tokens.
const abiJSON = `[
{"type":"function","name":"exactInput","stateMutability":"payable","inputs":[{"name":"params","type":"tuple","components":[
 {"name":"path","type":"bytes"},{"name":"recipient","type":"address"},{"name":"deadline","type":"uint256"},
 {"name":"amountIn","type":"uint256"},{"name":"amountOutMinimum","type":"uint256"}]}],"outputs":[{"name":"amountOut","type":"uint256"}]},
{"type":"function","name":"multicall","stateMutability":"payable","inputs":[{"name":"data","type":"bytes[]"}],"outputs":[{"name":"results","type":"bytes[]"}]},
{"type":"function","name":"refundETH","stateMutability":"payable","inputs":[],"outputs":[]},
{"type":"function","name":"unwrapWHBAR","stateMutability":"payable","inputs":[{"name":"amountMinimum","type":"uint256"},{"name":"recipient","type":"address"}],"outputs":[]},
{"type":"function","name":"quoteExactInput","stateMutability":"nonpayable","inputs":[{"name":"path","type":"bytes"},{"name":"amountIn","type":"uint256"}],
 "outputs":[{"name":"amountOut","type":"uint256"},{"name":"sqrtPriceX96AfterList","type":"uint160[]"},{"name":"initializedTicksCrossedList","type":"uint32[]"},{"name":"gasEstimate","type":"uint256"}]},
{"type":"function","name":"approve","stateMutability":"nonpayable","inputs":[{"name":"spender","type":"address"},{"name":"amount","type":"uint256"}],"outputs":[{"name":"","type":"bool"}]},
{"type":"function","name":"allowance","stateMutability":"view","inputs":[{"name":"owner","type":"address"},{"name":"spender","type":"address"}],"outputs":[{"name":"","type":"uint256"}]}
]`

const (
	FEE_BYTES    = 3
	ADDRESS_SIZE = common.AddressLength
)

var (
	parsed         = mustParse()
	methods        = parsed.Methods
	TRANSFER_TOPIC = common.BytesToHash(crypto.Keccak256([]byte("Transfer(address,address,uint256)")))
)

func mustParse() abi.ABI {
	a, err := abi.JSON(strings.NewReader(abiJSON))
	if err != nil {
		panic(err)
	}
	return a
}

func encodePath(in common.Address, fee uint32, out common.Address) []byte {
	path := make([]byte, 0, 2*ADDRESS_SIZE+FEE_BYTES)
	path = append(path, in.Bytes()...)
	path = append(path, byte(fee>>16), byte(fee>>8), byte(fee))
	return append(path, out.Bytes()...)
}

type exactInputParams struct {
	Path             []byte
	Recipient        common.Address
	Deadline         *big.Int
	AmountIn         *big.Int
	AmountOutMinimum *big.Int
}
