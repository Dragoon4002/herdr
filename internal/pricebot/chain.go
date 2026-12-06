package pricebot

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/snehendu098/herdr/internal/hedera"
)

const (
	TESTNET_CHAIN_ID   = 296
	GAS_MARGIN_PERCENT = 110
	PERCENT            = 100
	ORACLE_ABI         = `[
	{"type":"function","name":"price","stateMutability":"view","inputs":[{"name":"asset","type":"address"}],"outputs":[{"name":"px","type":"uint256"},{"name":"updatedAt","type":"uint256"}]},
	{"type":"function","name":"setPrices","stateMutability":"nonpayable","inputs":[{"name":"assets","type":"address[]"},{"name":"prices","type":"uint256[]"}],"outputs":[]}
]`
)

var (
	oracleABI     = mustABI(ORACLE_ABI)
	errBadKey     = errors.New("pricebot: operator key is not a valid secp256k1 hex key")
	errBadPriceRV = errors.New("pricebot: unexpected price() return")
)

func mustABI(raw string) abi.ABI {
	parsed, err := abi.JSON(strings.NewReader(raw))
	if err != nil {
		panic(err)
	}
	return parsed
}

type EVMOracle struct {
	Backend hedera.Backend
	Oracle  common.Address
	ChainID *big.Int
	key     *ecdsa.PrivateKey
	from    common.Address
}

// The key error never wraps the input, so a malformed key cannot leak into logs.
func NewEVMOracle(backend hedera.Backend, oracle common.Address, hexKey string, chainID int64) (*EVMOracle, error) {
	key, err := crypto.HexToECDSA(strings.TrimPrefix(strings.TrimSpace(hexKey), "0x"))
	if err != nil {
		return nil, errBadKey
	}
	return &EVMOracle{backend, oracle, big.NewInt(chainID), key, crypto.PubkeyToAddress(key.PublicKey)}, nil
}

func (e *EVMOracle) Price(ctx context.Context, asset common.Address) (*big.Int, error) {
	data, err := oracleABI.Pack("price", asset)
	if err != nil {
		return nil, err
	}
	out, err := hedera.ReadCall(ctx, e.Backend, hedera.Call{To: e.Oracle, Data: data})
	if err != nil {
		return nil, err
	}
	values, err := oracleABI.Unpack("price", out)
	if err != nil || len(values) != 2 {
		return nil, errBadPriceRV
	}
	px, ok := values[0].(*big.Int)
	if !ok {
		return nil, errBadPriceRV
	}
	return px, nil
}

func (e *EVMOracle) SetPrices(ctx context.Context, assets []common.Address, prices []*big.Int) (Receipt, error) {
	data, err := oracleABI.Pack("setPrices", assets, prices)
	if err != nil {
		return Receipt{}, err
	}
	defer hedera.LockSigner(e.from)()
	signed, gasPrice, err := e.sign(ctx, hedera.Call{To: e.Oracle, Data: data})
	if err != nil {
		return Receipt{}, err
	}
	if err := e.Backend.SendTransaction(ctx, signed); err != nil {
		return Receipt{}, &hedera.UncertainError{TxHash: signed.Hash().Hex(), Err: err}
	}
	receipt, err := hedera.WaitReceipt(ctx, e.Backend, signed.Hash())
	if err != nil {
		return Receipt{}, err
	}
	return Receipt{TxHash: signed.Hash().Hex(), FeeWei: fee(receipt, gasPrice)}, nil
}

// Legacy tx with the RPC's gas price; Hedera charges part of unused gas, so the margin stays small.
func (e *EVMOracle) sign(ctx context.Context, call hedera.Call) (*types.Transaction, *big.Int, error) {
	gas, err := hedera.Preflight(ctx, e.Backend, e.from, call)
	if err != nil {
		return nil, nil, err
	}
	nonce, err := e.Backend.PendingNonceAt(ctx, e.from)
	if err != nil {
		return nil, nil, fmt.Errorf("pricebot: nonce: %w", err)
	}
	gasPrice, err := e.Backend.SuggestGasPrice(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("pricebot: gas price: %w", err)
	}
	tx := types.NewTx(&types.LegacyTx{Nonce: nonce, GasPrice: gasPrice, Gas: gas * GAS_MARGIN_PERCENT / PERCENT, To: &call.To, Data: call.Data})
	signed, err := types.SignTx(tx, types.NewEIP155Signer(e.ChainID), e.key)
	return signed, gasPrice, err
}

func fee(receipt *types.Receipt, gasPrice *big.Int) *big.Int {
	if receipt.EffectiveGasPrice != nil && receipt.EffectiveGasPrice.Sign() > 0 {
		gasPrice = receipt.EffectiveGasPrice
	}
	return new(big.Int).Mul(new(big.Int).SetUint64(receipt.GasUsed), gasPrice)
}
