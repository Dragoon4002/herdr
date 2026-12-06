package sodax

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/executor/trade"
	sodaxapi "github.com/snehendu098/herdr/internal/sodax"
)

type chain struct{ sent []*types.Transaction }

func (c *chain) CallContract(context.Context, ethereum.CallMsg, *big.Int) ([]byte, error) {
	return nil, nil
}
func (c *chain) EstimateGas(context.Context, ethereum.CallMsg) (uint64, error) { return 50_000, nil }
func (c *chain) PendingNonceAt(context.Context, common.Address) (uint64, error) {
	return uint64(len(c.sent)), nil
}
func (c *chain) SuggestGasPrice(context.Context) (*big.Int, error) { return big.NewInt(1), nil }
func (c *chain) SendTransaction(_ context.Context, tx *types.Transaction) error {
	c.sent = append(c.sent, tx)
	return nil
}
func (c *chain) TransactionReceipt(_ context.Context, h common.Hash) (*types.Receipt, error) {
	return &types.Receipt{Status: 1, TxHash: h}, nil
}

type signer struct{ key []byte }

func (s signer) Address() (common.Address, error) {
	k, _ := crypto.ToECDSA(s.key)
	return crypto.PubkeyToAddress(k.PublicKey), nil
}
func (s signer) SignEVM(tx *types.Transaction, id *big.Int) (*types.Transaction, error) {
	k, _ := crypto.ToECDSA(s.key)
	return types.SignTx(tx, types.LatestSignerForChainID(id), k)
}

type assoc struct{ ids []string }

func (a *assoc) EnsureAssociated(_ context.Context, id string) error {
	a.ids = append(a.ids, id)
	return nil
}

type api struct {
	finalStatus string
	submits     atomic.Int32
	cancels     atomic.Int32
	polls       atomic.Int32
}

func (a *api) server(t *testing.T) *sodaxapi.Client {
	mux := http.NewServeMux()
	reply := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
	}
	mux.HandleFunc("POST /v1/swaps/quote", reply(`{"quotedAmount":"5500000"}`))
	mux.HandleFunc("GET /v1/swaps/deadline", reply(`{"deadline":"1790000000"}`))
	mux.HandleFunc("POST /v1/swaps/allowance/check", reply(`{"valid":false}`))
	mux.HandleFunc("POST /v1/swaps/approve", reply(`{"tx":{"to":"0x000000000000000000000000000000000006f89a","data":"0x095ea7b3","value":"0"}}`))
	mux.HandleFunc("POST /v1/swaps/intents", reply(`{"tx":{"to":"0x0000000000000000000000000000000000000abc","data":"0x01","value":"0x0"},
		"intent":{"intentId":"1"},"relayData":{"address":"0x1","payload":"0xpay"}}`))
	mux.HandleFunc("POST /v1/swaps/submit-tx", func(w http.ResponseWriter, _ *http.Request) {
		if a.submits.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"status":"inserted","message":""}}`))
	})
	mux.HandleFunc("GET /v1/swaps/submit-tx/status", func(w http.ResponseWriter, _ *http.Request) {
		status := "relaying"
		if a.polls.Add(1) > 1 {
			status = a.finalStatus
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"status":"` + status + `","userMessage":"solver declined","result":{"intent_hash":"0xih"}}}`))
	})
	mux.HandleFunc("POST /v1/swaps/intents/cancel", func(w http.ResponseWriter, _ *http.Request) {
		a.cancels.Add(1)
		_, _ = w.Write([]byte(`{"tx":{"to":"0x0000000000000000000000000000000000000abc","data":"0x02"}}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &sodaxapi.Client{BaseURL: srv.URL, HTTP: srv.Client()}
}

func venue(t *testing.T, pool *pgxpool.Pool, a *api) (*Venue, *chain, *assoc) {
	key, _ := crypto.GenerateKey()
	reg := tokens.SaucerSwap()
	reg["NVDA"] = tokens.Token{Symbol: "NVDA", TokenID: "0.0.10839711", EVMAddress: "0x0000000000000000000000000000000000a5659f", Decimals: 8}
	c, as := &chain{}, &assoc{}
	return &Venue{API: a.server(t), Backend: c, Signer: signer{key: crypto.FromECDSA(key)}, Tokens: reg, Assoc: as,
		DB: pool, PollEvery: time.Millisecond, SettleTimeout: 5 * time.Second}, c, as
}

func liveOrder(t *testing.T, pool *pgxpool.Pool) ledger.Order {
	var order ledger.Order
	err := pgx.BeginFunc(context.Background(), pool, func(tx pgx.Tx) error {
		var err error
		order, err = ledger.CreateOrder(context.Background(), tx, trade.Action{Type: trade.StockSwap, Venue: trade.VenueSodax,
			AssetIn: "USDC", AssetOut: "NVDA", Amount: "10000000", Decimals: 6, Source: "user"}, trade.Live, ledger.StatusSubmitted)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return order
}

func intentState(t *testing.T, pool *pgxpool.Pool) (string, *string) {
	var state string
	var hash *string
	_ = pool.QueryRow(context.Background(), `SELECT state, intent_hash FROM exec.sodax_intents`).Scan(&state, &hash)
	return state, hash
}

func TestSolvedIntentFills(t *testing.T) {
	pool := exectest.Pool(t)
	a := &api{finalStatus: "solved"}
	v, c, as := venue(t, pool, a)
	ctx := context.Background()
	order := liveOrder(t, pool)
	p, err := v.Submit(ctx, order, 100, "180")
	if err != nil {
		t.Fatal(err)
	}
	if len(as.ids) != 1 || as.ids[0] != "0.0.10839711" || len(c.sent) != 2 || a.submits.Load() != 2 {
		t.Fatalf("assoc %v sent %d submits %d", as.ids, len(c.sent), a.submits.Load())
	}
	if err := v.Settle(ctx, p); err != nil {
		t.Fatal(err)
	}
	state, hash := intentState(t, pool)
	got, _ := ledger.GetOrder(ctx, pool, order.ID)
	if state != StateSolved || hash == nil || *hash != "0xih" || got.Status != ledger.StatusFilled || got.VenueRef == nil {
		t.Fatalf("state %s hash %v order %+v", state, hash, got)
	}
	h, _ := ledger.Holdings(ctx, pool, trade.Live)
	if h["NVDA"].Units().String() != "5500000" {
		t.Fatalf("holdings %v", h)
	}
}

func TestFailedIntentCancelsAndFailsOrder(t *testing.T) {
	pool := exectest.Pool(t)
	a := &api{finalStatus: "failed"}
	v, c, _ := venue(t, pool, a)
	ctx := context.Background()
	order := liveOrder(t, pool)
	p, err := v.Submit(ctx, order, 100, "180")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Settle(ctx, p); err != nil {
		t.Fatal(err)
	}
	state, _ := intentState(t, pool)
	got, _ := ledger.GetOrder(ctx, pool, order.ID)
	if state != StateFailed || got.Status != ledger.StatusFailed || a.cancels.Load() != 1 || len(c.sent) != 3 {
		t.Fatalf("state %s order %s cancels %d sent %d", state, got.Status, a.cancels.Load(), len(c.sent))
	}
	var reason string
	_ = pool.QueryRow(ctx, `SELECT payload->>'reason' FROM shared.events WHERE type = $1`, events.OrderFailed).Scan(&reason)
	if reason != "solver declined" {
		t.Fatalf("reason %q", reason)
	}
}

func TestSettleTimeoutCancels(t *testing.T) {
	pool := exectest.Pool(t)
	a := &api{finalStatus: "relaying"}
	v, _, _ := venue(t, pool, a)
	v.SettleTimeout = 20 * time.Millisecond
	ctx := context.Background()
	p, err := v.Submit(ctx, liveOrder(t, pool), 100, "180")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Settle(ctx, p); err != nil {
		t.Fatal(err)
	}
	if state, _ := intentState(t, pool); state != StateTimeout || a.cancels.Load() != 1 {
		t.Fatalf("state %s cancels %d", state, a.cancels.Load())
	}
}

func TestRefusesUnexpectedTransactions(t *testing.T) {
	pool := exectest.Pool(t)
	v, c, _ := venue(t, pool, &api{finalStatus: "solved"})
	cases := []struct {
		tx   sodaxapi.EVMTx
		want expectation
	}{
		{sodaxapi.EVMTx{To: "0x0000000000000000000000000000000000000bad", Data: "0x"}, expectation{to: &common.Address{1}, maxValue: new(big.Int)}},
		{sodaxapi.EVMTx{To: "0x0000000000000000000000000000000000000abc", Data: "0x", Value: []byte(`"1"`)}, expectation{maxValue: new(big.Int)}},
		{sodaxapi.EVMTx{From: "0x0000000000000000000000000000000000000001", To: "0x0000000000000000000000000000000000000abc", Data: "0x"}, expectation{maxValue: new(big.Int)}},
		{sodaxapi.EVMTx{To: "not-an-address", Data: "0x"}, expectation{maxValue: new(big.Int)}},
	}
	for i, c2 := range cases {
		if _, err := v.broadcast(context.Background(), c2.tx, c2.want); !errors.Is(err, ErrUnsafeTx) {
			t.Errorf("case %d: err %v", i, err)
		}
	}
	if len(c.sent) != 0 {
		t.Fatal("unsafe tx was sent")
	}
}
