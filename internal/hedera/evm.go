package hedera

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	MAINNET_CHAIN_ID     = 295
	DEFAULT_HASHIO_URL   = "https://mainnet.hashio.io/api"
	RECEIPT_POLL         = 2 * time.Second
	RECEIPT_TIMEOUT      = 90 * time.Second
	GAS_MARGIN_PERCENT   = 115
	PERCENT              = 100
	WEIBAR_PER_TINYBAR   = 10_000_000_000
	RECEIPT_STATUS_OK    = 1
	MAX_PREFLIGHT_REASON = 256
)

var (
	ErrPreflight = errors.New("hedera: preflight failed")
	ErrReverted  = errors.New("hedera: transaction reverted")
	ErrUncertain = errors.New("hedera: transaction outcome unknown")
	signerLocks  sync.Map
)

// A broadcast that may have landed: callers must reconcile via the mirror node, never retry blindly.
type UncertainError struct {
	TxHash string
	Err    error
}

func (e *UncertainError) Error() string {
	return fmt.Sprintf("hedera: tx %s outcome unknown: %v", e.TxHash, e.Err)
}
func (e *UncertainError) Unwrap() []error { return []error{ErrUncertain, e.Err} }

// One lock per signer serialises every broadcast so nonces never collide.
func LockSigner(addr common.Address) func() {
	mu, _ := signerLocks.LoadOrStore(addr, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	return mu.(*sync.Mutex).Unlock
}

type Backend interface {
	CallContract(ctx context.Context, msg ethereum.CallMsg, blockNumber *big.Int) ([]byte, error)
	EstimateGas(ctx context.Context, msg ethereum.CallMsg) (uint64, error)
	PendingNonceAt(ctx context.Context, account common.Address) (uint64, error)
	SuggestGasPrice(ctx context.Context) (*big.Int, error)
	SendTransaction(ctx context.Context, tx *types.Transaction) error
	TransactionReceipt(ctx context.Context, txHash common.Hash) (*types.Receipt, error)
}

type Signer interface {
	Address() (common.Address, error)
	SignEVM(tx *types.Transaction, chainID *big.Int) (*types.Transaction, error)
}

type Call struct {
	To    common.Address
	Data  []byte
	Value *big.Int
}

func Dial(ctx context.Context, rpcURL string) (*ethclient.Client, error) {
	client, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		return nil, fmt.Errorf("hedera: dial rpc: %w", err) // the url may embed an api key
	}
	return client, nil
}

// There is no testnet in this deployment: every live call must survive eth_call and estimateGas first.
func Preflight(ctx context.Context, b Backend, from common.Address, call Call) (uint64, error) {
	msg := ethereum.CallMsg{From: from, To: &call.To, Data: call.Data, Value: call.Value}
	if _, err := b.CallContract(ctx, msg, nil); err != nil {
		return 0, fmt.Errorf("%w: eth_call: %s", ErrPreflight, short(err))
	}
	gas, err := b.EstimateGas(ctx, msg)
	if err != nil {
		return 0, fmt.Errorf("%w: estimateGas: %s", ErrPreflight, short(err))
	}
	return gas, nil
}

func ReadCall(ctx context.Context, b Backend, call Call) ([]byte, error) {
	out, err := b.CallContract(ctx, ethereum.CallMsg{To: &call.To, Data: call.Data, Value: call.Value}, nil)
	if err != nil {
		return nil, fmt.Errorf("hedera: eth_call: %w", err)
	}
	return out, nil
}

func Execute(ctx context.Context, b Backend, s Signer, call Call) (*types.Receipt, error) {
	from, err := s.Address()
	if err != nil {
		return nil, err
	}
	defer LockSigner(from)()
	signed, err := Sign(ctx, b, s, call)
	if err != nil {
		return nil, err
	}
	hash := signed.Hash()
	if err := b.SendTransaction(ctx, signed); err != nil {
		return nil, &UncertainError{TxHash: hash.Hex(), Err: err}
	}
	receipt, err := WaitReceipt(ctx, b, hash)
	if err != nil && !errors.Is(err, ErrReverted) {
		return nil, &UncertainError{TxHash: hash.Hex(), Err: err}
	}
	return receipt, err
}

func Sign(ctx context.Context, b Backend, s Signer, call Call) (*types.Transaction, error) {
	from, err := s.Address()
	if err != nil {
		return nil, err
	}
	gas, err := Preflight(ctx, b, from, call)
	if err != nil {
		return nil, err
	}
	nonce, err := b.PendingNonceAt(ctx, from)
	if err != nil {
		return nil, fmt.Errorf("hedera: nonce: %w", err)
	}
	gasPrice, err := b.SuggestGasPrice(ctx)
	if err != nil {
		return nil, fmt.Errorf("hedera: gas price: %w", err)
	}
	// Hedera charges a share of unused gas, so the margin stays small.
	tx := types.NewTx(&types.LegacyTx{Nonce: nonce, GasPrice: gasPrice, Gas: gas * GAS_MARGIN_PERCENT / PERCENT,
		To: &call.To, Value: valueOrZero(call.Value), Data: call.Data})
	return s.SignEVM(tx, big.NewInt(MAINNET_CHAIN_ID))
}

func WaitReceipt(ctx context.Context, b Backend, hash common.Hash) (*types.Receipt, error) {
	ctx, cancel := context.WithTimeout(ctx, RECEIPT_TIMEOUT)
	defer cancel()
	for {
		receipt, err := b.TransactionReceipt(ctx, hash)
		if err == nil && receipt != nil {
			return checkReceipt(receipt)
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("hedera: receipt %s: %w", hash.Hex(), ctx.Err())
		case <-time.After(RECEIPT_POLL):
		}
	}
}

func checkReceipt(r *types.Receipt) (*types.Receipt, error) {
	if r.Status != RECEIPT_STATUS_OK {
		return r, fmt.Errorf("%w: %s", ErrReverted, r.TxHash.Hex())
	}
	return r, nil
}

func valueOrZero(v *big.Int) *big.Int {
	if v == nil {
		return new(big.Int)
	}
	return v
}

func TinybarToWeibar(tinybar *big.Int) *big.Int {
	return new(big.Int).Mul(tinybar, big.NewInt(WEIBAR_PER_TINYBAR))
}

func short(err error) string {
	msg := err.Error()
	if len(msg) > MAX_PREFLIGHT_REASON {
		return msg[:MAX_PREFLIGHT_REASON]
	}
	return msg
}
