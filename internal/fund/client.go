package fund

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/snehendu098/herdr/internal/hedera"
)

const (
	// Hedera bills at least 80% of the gas limit, so the margin over the estimate stays small.
	GAS_MARGIN_PERCENT = 120
	PERCENT            = 100
	PRIVATE_KEY_HEX    = 64
)

var ErrInvalidKey = errors.New("fund: operator key is not a secp256k1 private key")

type Client struct {
	backend hedera.Backend
	key     *ecdsa.PrivateKey
	from    common.Address
	chainID *big.Int
	dep     Deployments
}

func New(backend hedera.Backend, keyHex string, dep Deployments) (*Client, error) {
	key, err := parseKey(keyHex)
	if err != nil {
		return nil, err
	}
	return &Client{backend: backend, key: key, from: crypto.PubkeyToAddress(key.PublicKey),
		chainID: big.NewInt(TESTNET_CHAIN_ID), dep: dep}, nil
}

// Hedera portal exports DER-wrapped keys; the raw scalar is always the trailing 32 bytes.
func parseKey(keyHex string) (*ecdsa.PrivateKey, error) {
	hexKey := strings.TrimPrefix(strings.TrimSpace(keyHex), "0x")
	if len(hexKey) > PRIVATE_KEY_HEX {
		hexKey = hexKey[len(hexKey)-PRIVATE_KEY_HEX:]
	}
	key, err := crypto.HexToECDSA(hexKey)
	if err != nil {
		return nil, ErrInvalidKey // never wrap: the parse error may quote key material
	}
	return key, nil
}

func (c *Client) Address() common.Address { return c.from }

func (c *Client) Deployments() Deployments { return c.dep }

func (c *Client) call(ctx context.Context, to common.Address, method string, args ...any) ([]any, error) {
	data, err := ABI.Pack(method, args...)
	if err != nil {
		return nil, fmt.Errorf("fund: pack %s: %w", method, err)
	}
	// No sender: Hedera rejects eth_call from an address without an account.
	out, err := c.backend.CallContract(ctx, ethereum.CallMsg{To: &to, Data: data}, nil)
	if err != nil {
		return nil, fmt.Errorf("fund: call %s: %w", method, err)
	}
	return ABI.Unpack(method, out)
}

func (c *Client) send(ctx context.Context, to common.Address, method string, args ...any) (*types.Receipt, error) {
	data, err := ABI.Pack(method, args...)
	if err != nil {
		return nil, fmt.Errorf("fund: pack %s: %w", method, err)
	}
	defer hedera.LockSigner(c.from)()
	signed, err := c.sign(ctx, ethereum.CallMsg{From: c.from, To: &to, Data: data})
	if err != nil {
		return nil, fmt.Errorf("fund: %s: %w", method, err)
	}
	if err := c.backend.SendTransaction(ctx, signed); err != nil {
		return nil, &hedera.UncertainError{TxHash: signed.Hash().Hex(), Err: err}
	}
	receipt, err := hedera.WaitReceipt(ctx, c.backend, signed.Hash())
	if err != nil && !errors.Is(err, hedera.ErrReverted) {
		return nil, &hedera.UncertainError{TxHash: signed.Hash().Hex(), Err: err}
	}
	return receipt, err
}

// eth_call first so a revert surfaces its reason before any gas is spent.
func (c *Client) sign(ctx context.Context, msg ethereum.CallMsg) (*types.Transaction, error) {
	gas, err := hedera.Preflight(ctx, c.backend, c.from, hedera.Call{To: *msg.To, Data: msg.Data})
	if err != nil {
		return nil, err
	}
	nonce, err := c.backend.PendingNonceAt(ctx, c.from)
	if err != nil {
		return nil, fmt.Errorf("nonce: %w", err)
	}
	gasPrice, err := c.backend.SuggestGasPrice(ctx)
	if err != nil {
		return nil, fmt.Errorf("gas price: %w", err)
	}
	tx := types.NewTx(&types.LegacyTx{Nonce: nonce, GasPrice: gasPrice, Gas: GasLimit(gas), To: msg.To, Value: new(big.Int), Data: msg.Data})
	return types.SignTx(tx, types.NewEIP155Signer(c.chainID), c.key)
}

func GasLimit(estimate uint64) uint64 { return estimate * GAS_MARGIN_PERCENT / PERCENT }

func address(hex string) common.Address { return common.HexToAddress(hex) }
