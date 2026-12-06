package sodax

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"

	sodaxapi "github.com/snehendu098/herdr/internal/sodax"
)

const (
	MethodApprove     = "approve"
	MethodDeposit     = "transfer"
	MethodSendMessage = "sendMessage"
	SELECTOR_LEN      = 4
	guardABIJSON      = `[
{"type":"function","name":"approve","inputs":[{"name":"spender","type":"address"},{"name":"amount","type":"uint256"}]},
{"type":"function","name":"transfer","inputs":[{"name":"token","type":"address"},{"name":"to","type":"bytes"},{"name":"amount","type":"uint256"},{"name":"data","type":"bytes"}]},
{"type":"function","name":"sendMessage","inputs":[{"name":"dstChainId","type":"uint256"},{"name":"dstAddress","type":"bytes"},{"name":"payload","type":"bytes"}]}
]`
)

// Hedera account of the SpokeAssetManager; solver payouts arrive from it.
const ASSET_MANAGER_ACCOUNT = "0.0.10495847"

// Hedera spoke contracts from SODAX config.chains.hedera.addresses.
var (
	ASSET_MANAGER = common.HexToAddress("0x0df73542cC68bDC01b361d231c60F726B0e0bC05")
	CONNECTION    = common.HexToAddress("0x4555aC13D7338D9E671584C1D118c06B2a3C88eD")
	guardABI      = mustABI(guardABIJSON)
)

type expectation struct {
	to       common.Address
	method   string
	maxValue *big.Int
	args     func([]any) error
}

func mustABI(js string) abi.ABI {
	parsed, err := abi.JSON(strings.NewReader(js))
	if err != nil {
		panic(err)
	}
	return parsed
}

func approveOf(token common.Address, maxAmount *big.Int) expectation {
	return expectation{to: token, method: MethodApprove, maxValue: new(big.Int), args: func(a []any) error {
		if a[0].(common.Address) != ASSET_MANAGER {
			return fmt.Errorf("%w: approve spender %s", ErrUnsafeTx, a[0].(common.Address).Hex())
		}
		return capped("approve amount", a[1].(*big.Int), maxAmount)
	}}
}

func depositOf(token common.Address, amount, maxValue *big.Int) expectation {
	return expectation{to: ASSET_MANAGER, method: MethodDeposit, maxValue: maxValue, args: func(a []any) error {
		if a[0].(common.Address) != token {
			return fmt.Errorf("%w: deposit token %s", ErrUnsafeTx, a[0].(common.Address).Hex())
		}
		return capped("deposit amount", a[2].(*big.Int), amount)
	}}
}

func cancelTx() expectation {
	return expectation{to: CONNECTION, method: MethodSendMessage, maxValue: new(big.Int), args: func([]any) error { return nil }}
}

func capped(what string, got, max *big.Int) error {
	if got.Cmp(max) > 0 {
		return fmt.Errorf("%w: %s %s exceeds %s", ErrUnsafeTx, what, got, max)
	}
	return nil
}

func (v *Venue) check(tx sodaxapi.EVMTx, value *big.Int, data []byte, want expectation) error {
	wallet, err := v.Signer.Address()
	if err != nil {
		return err
	}
	switch {
	case !common.IsHexAddress(tx.To) || common.HexToAddress(tx.To) != want.to:
		return fmt.Errorf("%w: to %q, expected %s", ErrUnsafeTx, tx.To, want.to.Hex())
	case !common.IsHexAddress(tx.From) || common.HexToAddress(tx.From) != wallet:
		return fmt.Errorf("%w: from %q is not our wallet", ErrUnsafeTx, tx.From)
	case value.Cmp(want.maxValue) > 0:
		return fmt.Errorf("%w: value %s exceeds %s", ErrUnsafeTx, value, want.maxValue)
	}
	args, err := decodeCall(data, want.method)
	if err != nil {
		return err
	}
	return want.args(args)
}

func decodeCall(data []byte, method string) ([]any, error) {
	if len(data) < SELECTOR_LEN {
		return nil, fmt.Errorf("%w: calldata too short", ErrUnsafeTx)
	}
	m, err := guardABI.MethodById(data[:SELECTOR_LEN])
	if err != nil || m.Name != method {
		return nil, fmt.Errorf("%w: selector %s, expected %s", ErrUnsafeTx, hexutil.Encode(data[:SELECTOR_LEN]), method)
	}
	args, err := m.Inputs.Unpack(data[SELECTOR_LEN:])
	if err != nil {
		return nil, fmt.Errorf("%w: calldata: %v", ErrUnsafeTx, err)
	}
	return args, nil
}
