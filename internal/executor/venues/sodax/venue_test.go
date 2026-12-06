package sodax

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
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

type received struct{ amount atomic.Int64 }

func (r *received) Received(context.Context, tokens.Token, time.Time) (*big.Int, error) {
	return big.NewInt(r.amount.Load()), nil
}

type api struct {
	from        string
	finalStatus string
	relayingFor int32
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
	approve := txJSON(a.from, USDC_ADDR, calldata(t, MethodApprove, ASSET_MANAGER, big.NewInt(10_000_000)), "0")
	mux.HandleFunc("POST /v1/swaps/approve", reply(`{"tx":`+approve+`}`))
	deposit := txJSON(a.from, ASSET_MANAGER.Hex(), calldata(t, MethodDeposit, common.HexToAddress(USDC_ADDR), []byte{1}, big.NewInt(10_000_000), []byte{}), "0x0")
	mux.HandleFunc("POST /v1/swaps/intents", reply(`{"tx":`+deposit+`,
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
		if a.polls.Add(1) > max(a.relayingFor, 1) {
			status = a.finalStatus
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"status":"` + status + `","userMessage":"solver declined","result":{"intent_hash":"0xih"}}}`))
	})
	mux.HandleFunc("POST /v1/swaps/intents/cancel", func(w http.ResponseWriter, _ *http.Request) {
		a.cancels.Add(1)
		_, _ = w.Write([]byte(`{"tx":` + txJSON(a.from, CONNECTION.Hex(), calldata(t, MethodSendMessage, big.NewInt(1), []byte{1}, []byte{2}), "0") + `}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &sodaxapi.Client{BaseURL: srv.URL, HTTP: srv.Client()}
}

func venue(t *testing.T, pool *pgxpool.Pool, a *api) (*Venue, *chain, *assoc) {
	v, c, as, _ := venueWith(t, pool, a, 5_400_000)
	return v, c, as
}

func venueWith(t *testing.T, pool *pgxpool.Pool, a *api, got int64) (*Venue, *chain, *assoc, *received) {
	key, _ := crypto.GenerateKey()
	reg := tokens.SaucerSwap()
	reg["NVDA"] = tokens.Token{Symbol: "NVDA", TokenID: "0.0.10839711", EVMAddress: "0x0000000000000000000000000000000000a5659f", Decimals: 8}
	c, as := &chain{}, &assoc{}
	s := signer{key: crypto.FromECDSA(key)}
	wallet, _ := s.Address()
	a.from = wallet.Hex()
	r := &received{}
	r.amount.Store(got)
	return &Venue{API: a.server(t), Backend: c, Signer: s, Tokens: reg, Assoc: as, Chain: r,
		DB: pool, PollEvery: time.Millisecond, SettleTimeout: 5 * time.Second}, c, as, r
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
	if h["NVDA"].Units().String() != "5400000" {
		t.Fatalf("holdings %v", h)
	}
}

func TestFailedIntentCancelsAndFailsOrder(t *testing.T) {
	pool := exectest.Pool(t)
	a := &api{finalStatus: "failed"}
	v, c, _, _ := venueWith(t, pool, a, 0)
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
	v, _, _, _ := venueWith(t, pool, a, 0)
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

const USDC_ADDR = "0x000000000000000000000000000000000006f89a"

func calldata(t *testing.T, method string, args ...any) string {
	data, err := guardABI.Pack(method, args...)
	if err != nil {
		t.Fatal(err)
	}
	return hexutil.Encode(data)
}

func txJSON(from, to, data, value string) string {
	return fmt.Sprintf(`{"from":%q,"to":%q,"data":%q,"value":%q}`, from, to, data, value)
}

func TestRefusesUnexpectedTransactions(t *testing.T) {
	pool := exectest.Pool(t)
	v, c, _ := venue(t, pool, &api{finalStatus: "solved"})
	wallet, _ := v.Signer.Address()
	me, usdc, amt := wallet.Hex(), common.HexToAddress(USDC_ADDR), big.NewInt(10_000_000)
	approve, deposit := approveOf(usdc, amt), depositOf(usdc, amt, new(big.Int))
	erc20Transfer := "0xa9059cbb" + strings.Repeat("0", 128)
	cases := []struct {
		name string
		tx   sodaxapi.EVMTx
		want expectation
	}{
		{"approve foreign spender", tx(me, USDC_ADDR, calldata(t, MethodApprove, common.Address{9}, amt), ""), approve},
		{"approve too much", tx(me, USDC_ADDR, calldata(t, MethodApprove, ASSET_MANAGER, big.NewInt(10_000_001)), ""), approve},
		{"erc20 transfer", tx(me, USDC_ADDR, erc20Transfer, ""), approve},
		{"unknown selector", tx(me, ASSET_MANAGER.Hex(), "0xdeadbeef", ""), deposit},
		{"deposit elsewhere", tx(me, CONNECTION.Hex(), calldata(t, MethodDeposit, usdc, []byte{1}, amt, []byte{}), ""), deposit},
		{"deposit too much", tx(me, ASSET_MANAGER.Hex(), calldata(t, MethodDeposit, usdc, []byte{1}, big.NewInt(10_000_001), []byte{}), ""), deposit},
		{"deposit other token", tx(me, ASSET_MANAGER.Hex(), calldata(t, MethodDeposit, common.Address{7}, []byte{1}, amt, []byte{}), ""), deposit},
		{"empty from", tx("", ASSET_MANAGER.Hex(), calldata(t, MethodDeposit, usdc, []byte{1}, amt, []byte{}), ""), deposit},
		{"foreign from", tx(common.Address{1}.Hex(), ASSET_MANAGER.Hex(), calldata(t, MethodDeposit, usdc, []byte{1}, amt, []byte{}), ""), deposit},
		{"value on token deposit", tx(me, ASSET_MANAGER.Hex(), calldata(t, MethodDeposit, usdc, []byte{1}, amt, []byte{}), `"1"`), deposit},
		{"cancel elsewhere", tx(me, ASSET_MANAGER.Hex(), calldata(t, MethodSendMessage, big.NewInt(1), []byte{1}, []byte{2}), ""), cancelTx()},
	}
	for _, tc := range cases {
		if _, err := v.broadcast(context.Background(), tc.tx, tc.want); !errors.Is(err, ErrUnsafeTx) {
			t.Errorf("%s: err %v", tc.name, err)
		}
	}
	if len(c.sent) != 0 {
		t.Fatal("unsafe tx was sent")
	}
}

func tx(from, to, data, value string) sodaxapi.EVMTx {
	t := sodaxapi.EVMTx{From: from, To: to, Data: data}
	if value != "" {
		t.Value = []byte(value)
	}
	return t
}

// SODAX inputAmount for HBAR is tinybars (8 dec); msg.value is the same amount in weibars.
func TestHbarDepositUnits(t *testing.T) {
	pool := exectest.Pool(t)
	v, c, _ := venue(t, pool, &api{finalStatus: "solved"})
	wallet, _ := v.Signer.Address()
	order := ledger.Order{AssetIn: tokens.HBAR, AssetOut: "USDC"}
	params := sodaxapi.IntentParams{InputToken: tokens.NATIVE_ADDRESS, InputAmount: "100000000"}
	data := calldata(t, MethodDeposit, common.Address{}, []byte{1}, big.NewInt(100_000_000), []byte{})
	weibar := `"1000000000000000000"`
	if _, err := v.broadcast(context.Background(), tx(wallet.Hex(), ASSET_MANAGER.Hex(), data, weibar), v.deposit(order, params)); err != nil {
		t.Fatal(err)
	}
	over := `"1000000000000000001"`
	if _, err := v.broadcast(context.Background(), tx(wallet.Hex(), ASSET_MANAGER.Hex(), data, over), v.deposit(order, params)); !errors.Is(err, ErrUnsafeTx) {
		t.Fatalf("over-value accepted: %v", err)
	}
	if len(c.sent) != 1 {
		t.Fatalf("sent %d", len(c.sent))
	}
}
