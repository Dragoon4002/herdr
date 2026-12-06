package hedera

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestMirrorAccountAndAssociations(t *testing.T) {
	var hits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/accounts/0.0.42", func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"account":"0.0.42","evm_address":"0xabc","balance":{"balance":1500000000}}`))
	})
	mux.HandleFunc("GET /api/v1/accounts/0.0.42/tokens", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tokens":[{"token_id":"0.0.456858","balance":5000000}]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	m := Mirror{BaseURL: srv.URL, HTTP: srv.Client()}
	ctx := context.Background()

	acct, err := m.Account(ctx, "0.0.42")
	if err != nil || acct.Balance.Balance != 1500000000 || hits.Load() != 2 {
		t.Fatalf("account %+v %v hits %d", acct, err, hits.Load())
	}
	if ok, _ := m.Associated(ctx, "0.0.42", "0.0.456858"); !ok {
		t.Fatal("USDC should be associated")
	}
	if ok, _ := m.Associated(ctx, "0.0.42", "0.0.10839711"); ok {
		t.Fatal("NVDA should not be associated")
	}
	if _, err := m.Account(ctx, "0.0.404"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing account err %v", err)
	}
}

type fakeBackend struct {
	callErr, estimateErr error
	sent                 *types.Transaction
	status               uint64
}

func (f *fakeBackend) CallContract(context.Context, ethereum.CallMsg, *big.Int) ([]byte, error) {
	return []byte{1}, f.callErr
}
func (f *fakeBackend) EstimateGas(context.Context, ethereum.CallMsg) (uint64, error) {
	return 100_000, f.estimateErr
}
func (f *fakeBackend) PendingNonceAt(context.Context, common.Address) (uint64, error) { return 7, nil }
func (f *fakeBackend) SuggestGasPrice(context.Context) (*big.Int, error) {
	return big.NewInt(710_000_000_000), nil
}
func (f *fakeBackend) SendTransaction(_ context.Context, tx *types.Transaction) error {
	f.sent = tx
	return nil
}
func (f *fakeBackend) TransactionReceipt(_ context.Context, h common.Hash) (*types.Receipt, error) {
	return &types.Receipt{Status: f.status, TxHash: h}, nil
}

type keySigner struct{ key []byte }

func (k keySigner) Address() (common.Address, error) {
	key, _ := crypto.ToECDSA(k.key)
	return crypto.PubkeyToAddress(key.PublicKey), nil
}
func (k keySigner) SignEVM(tx *types.Transaction, chainID *big.Int) (*types.Transaction, error) {
	key, _ := crypto.ToECDSA(k.key)
	return types.SignTx(tx, types.LatestSignerForChainID(chainID), key)
}

func signer(t *testing.T) keySigner {
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return keySigner{key: crypto.FromECDSA(key)}
}

func TestExecuteSignsWithMarginAndChainID(t *testing.T) {
	b := &fakeBackend{status: 1}
	s := signer(t)
	call := Call{To: common.HexToAddress("0x3c437a"), Data: []byte{0xde, 0xad}}
	if _, err := Execute(context.Background(), b, s, call); err != nil {
		t.Fatal(err)
	}
	if b.sent.Gas() != 115_000 || b.sent.Nonce() != 7 || b.sent.ChainId().Int64() != MAINNET_CHAIN_ID {
		t.Fatalf("tx gas %d nonce %d chain %s", b.sent.Gas(), b.sent.Nonce(), b.sent.ChainId())
	}
}

func TestExecuteStopsOnPreflightFailure(t *testing.T) {
	for _, b := range []*fakeBackend{{callErr: errors.New("execution reverted")}, {estimateErr: errors.New("out of gas")}} {
		_, err := Execute(context.Background(), b, signer(t), Call{To: common.Address{1}})
		if !errors.Is(err, ErrPreflight) || b.sent != nil {
			t.Fatalf("err %v sent %v", err, b.sent)
		}
	}
}

func TestExecuteReportsRevert(t *testing.T) {
	b := &fakeBackend{status: 0}
	if _, err := Execute(context.Background(), b, signer(t), Call{To: common.Address{1}}); !errors.Is(err, ErrReverted) {
		t.Fatalf("err %v", err)
	}
}

func TestTinybarToWeibar(t *testing.T) {
	if got := TinybarToWeibar(big.NewInt(100_000_000)); got.String() != "1000000000000000000" {
		t.Fatalf("got %s", got)
	}
}

type nonceBackend struct {
	fakeBackend
	mu     sync.Mutex
	mined  uint64
	nonces []uint64
}

func (n *nonceBackend) PendingNonceAt(context.Context, common.Address) (uint64, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.mined, nil
}

func (n *nonceBackend) SendTransaction(_ context.Context, tx *types.Transaction) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.nonces = append(n.nonces, tx.Nonce())
	return nil
}

func (n *nonceBackend) TransactionReceipt(_ context.Context, h common.Hash) (*types.Receipt, error) {
	time.Sleep(5 * time.Millisecond)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.mined++
	return &types.Receipt{Status: RECEIPT_STATUS_OK, TxHash: h}, nil
}

func TestConcurrentExecutesUseDistinctNonces(t *testing.T) {
	b, s := &nonceBackend{}, signer(t)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := Execute(context.Background(), b, s, Call{To: common.Address{1}}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	seen := map[uint64]bool{}
	for _, n := range b.nonces {
		if seen[n] {
			t.Fatalf("nonce reused: %v", b.nonces)
		}
		seen[n] = true
	}
}

func TestCreditsCountsOnlyPayerTransfers(t *testing.T) {
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"transactions":[
			{"token_transfers":[{"token_id":"0.0.9","account":"0.0.77","amount":-500},{"token_id":"0.0.9","account":"0.0.5","amount":500}],"transfers":[]},
			{"token_transfers":[{"token_id":"0.0.9","account":"0.0.66","amount":-40},{"token_id":"0.0.9","account":"0.0.5","amount":40}],"transfers":[]},
			{"token_transfers":[],"transfers":[{"account":"0.0.77","amount":-300},{"account":"0.0.5","amount":300}]}]}`))
	}))
	defer srv.Close()
	m := Mirror{BaseURL: srv.URL, HTTP: srv.Client()}
	since := time.Unix(1700000000, 5)
	got, err := m.Credits(context.Background(), "0.0.5", "0.0.9", "0.0.77", since)
	if err != nil || got.String() != "500" {
		t.Fatalf("token credits %v %v", got, err)
	}
	if !strings.Contains(query, "timestamp=gt%3A1700000000.000000005") {
		t.Fatalf("query %s", query)
	}
	hbar, _ := m.Credits(context.Background(), "0.0.5", "", "0.0.77", since)
	if hbar.String() != "300" {
		t.Fatalf("hbar credits %v", hbar)
	}
}
