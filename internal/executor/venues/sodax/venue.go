package sodax

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/hedera"
	sodaxapi "github.com/snehendu098/herdr/internal/sodax"
)

const (
	DEFAULT_POLL           = 3 * time.Second
	DEFAULT_SETTLE_TIMEOUT = 2 * time.Minute
	DEADLINE_OFFSET        = 10 * time.Minute
	SUBMIT_RETRIES         = 5
	SUBMIT_BACKOFF         = time.Second
	BPS                    = 10_000

	StatePending   = "pending"
	StateSubmitted = "submitted"
	StateSolved    = "solved"
	StateFailed    = "failed"
	StateTimeout   = "timeout"
)

var (
	ErrUnknownToken = errors.New("sodax venue: unknown token")
	// The API hands us unsigned txs; we refuse any that could move more than the trade itself.
	ErrUnsafeTx = errors.New("sodax venue: refusing to sign unexpected transaction")
)

type Associator interface {
	EnsureAssociated(ctx context.Context, tokenID string) error
}

// Receiver reports what actually reached our account since a time; the chain, not the quote, sets fill size.
type Receiver interface {
	Received(ctx context.Context, token tokens.Token, since time.Time) (*big.Int, error)
}

type Venue struct {
	API           *sodaxapi.Client
	Backend       hedera.Backend
	Signer        hedera.Signer
	Tokens        tokens.Registry
	Assoc         Associator
	Chain         Receiver
	DB            *pgxpool.Pool
	PollEvery     time.Duration
	SettleTimeout time.Duration
}

type Pending struct {
	IntentRow int64
	Order     ledger.Order
	SrcTxHash string
	Intent    json.RawMessage
	Relay     string
	PriceOut  string
	Since     time.Time
}

func (v *Venue) Submit(ctx context.Context, order ledger.Order, slippageBps int64, priceOut string) (Pending, error) {
	in, out, err := v.legs(order)
	if err != nil {
		return Pending{}, err
	}
	if !out.Native() {
		if err := v.Assoc.EnsureAssociated(ctx, out.TokenID); err != nil {
			return Pending{}, err
		}
	}
	params, err := v.intentParams(ctx, order, in, out, slippageBps)
	if err != nil {
		return Pending{}, err
	}
	if err := v.ensureAllowance(ctx, in, params); err != nil {
		return Pending{}, err
	}
	return v.createAndBroadcast(ctx, order, params, priceOut)
}

func (v *Venue) legs(order ledger.Order) (tokens.Token, tokens.Token, error) {
	in, okIn := v.Tokens[order.AssetIn]
	out, okOut := v.Tokens[order.AssetOut]
	if !okIn || !okOut {
		return tokens.Token{}, tokens.Token{}, fmt.Errorf("%w: %s→%s", ErrUnknownToken, order.AssetIn, order.AssetOut)
	}
	return in, out, nil
}

func (v *Venue) intentParams(ctx context.Context, order ledger.Order, in, out tokens.Token, slippageBps int64) (sodaxapi.IntentParams, error) {
	quotedRaw, err := v.API.Quote(ctx, in.EVMAddress, out.EVMAddress, order.Amount)
	if err != nil {
		return sodaxapi.IntentParams{}, err
	}
	quoted, ok := new(big.Int).SetString(quotedRaw, 10)
	if !ok || quoted.Sign() <= 0 {
		return sodaxapi.IntentParams{}, fmt.Errorf("%w: quote %q", sodaxapi.ErrUnexpected, quotedRaw)
	}
	deadline, err := v.API.Deadline(ctx, DEADLINE_OFFSET)
	if err != nil {
		return sodaxapi.IntentParams{}, err
	}
	wallet, err := v.Signer.Address()
	if err != nil {
		return sodaxapi.IntentParams{}, err
	}
	minOut := new(big.Int).Quo(new(big.Int).Mul(quoted, big.NewInt(BPS-slippageBps)), big.NewInt(BPS))
	return sodaxapi.NewHederaIntent(in.EVMAddress, out.EVMAddress, order.Amount, minOut.String(), deadline, wallet.Hex()), nil
}

func (v *Venue) ensureAllowance(ctx context.Context, in tokens.Token, params sodaxapi.IntentParams) error {
	if in.Native() {
		return nil
	}
	valid, err := v.API.AllowanceValid(ctx, params)
	if err != nil || valid {
		return err
	}
	txs, err := v.API.ApproveTxs(ctx, params)
	if err != nil {
		return err
	}
	want := approveOf(common.HexToAddress(in.EVMAddress), amountUnits(params))
	for _, tx := range txs {
		if _, err := v.broadcast(ctx, tx, want); err != nil {
			return fmt.Errorf("sodax venue: approve: %w", err)
		}
	}
	return nil
}

func (v *Venue) createAndBroadcast(ctx context.Context, order ledger.Order, params sodaxapi.IntentParams, priceOut string) (Pending, error) {
	created, err := v.API.CreateIntent(ctx, params)
	if err != nil {
		return Pending{}, err
	}
	p := Pending{Order: order, Intent: created.Intent, Relay: created.RelayData.Payload, PriceOut: priceOut}
	if err := v.insertIntent(ctx, &p); err != nil {
		return Pending{}, err
	}
	if p.SrcTxHash, err = v.broadcast(ctx, created.Tx, v.deposit(order, params)); err != nil {
		if !errors.Is(err, hedera.ErrUncertain) {
			_ = v.setState(ctx, p.IntentRow, StateFailed, nil)
		}
		return Pending{}, err
	}
	if err := v.recordSubmitted(ctx, p); err != nil {
		return Pending{}, &hedera.UncertainError{TxHash: p.SrcTxHash, Err: err}
	}
	return p, v.submitWithRetry(ctx, p)
}

// SODAX takes HBAR inputAmount in tinybars (8 dec) but msg.value in weibars.
func (v *Venue) deposit(order ledger.Order, params sodaxapi.IntentParams) expectation {
	amount := amountUnits(params)
	value := new(big.Int)
	if v.Tokens[order.AssetIn].Native() {
		value = hedera.TinybarToWeibar(amount)
	}
	return depositOf(common.HexToAddress(params.InputToken), amount, value)
}

func amountUnits(params sodaxapi.IntentParams) *big.Int {
	n, ok := new(big.Int).SetString(params.InputAmount, 10)
	if !ok {
		return new(big.Int)
	}
	return n
}

func (v *Venue) broadcast(ctx context.Context, tx sodaxapi.EVMTx, want expectation) (string, error) {
	value, err := tx.ValueWei()
	if err != nil {
		return "", err
	}
	data, err := hexutil.Decode(tx.Data)
	if err != nil {
		return "", fmt.Errorf("%w: tx data: %v", ErrUnsafeTx, err)
	}
	if err := v.check(tx, value, data, want); err != nil {
		return "", err
	}
	receipt, err := hedera.Execute(ctx, v.Backend, v.Signer, hedera.Call{To: common.HexToAddress(tx.To), Data: data, Value: value})
	if err != nil {
		return "", err
	}
	return receipt.TxHash.Hex(), nil
}

// The deposit is already on chain, so a relay failure leaves the order for resume, never failed.
func (v *Venue) submitWithRetry(ctx context.Context, p Pending) error {
	req := v.submitRequest(p)
	var err error
	for attempt := range SUBMIT_RETRIES {
		if _, err = v.API.SubmitTx(ctx, req); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(SUBMIT_BACKOFF << attempt):
		}
	}
	return &hedera.UncertainError{TxHash: p.SrcTxHash, Err: fmt.Errorf("sodax venue: submit-tx: %w", err)}
}

func (v *Venue) submitRequest(p Pending) sodaxapi.SubmitRequest {
	wallet, _ := v.Signer.Address()
	return sodaxapi.SubmitRequest{TxHash: p.SrcTxHash, SrcChainKey: sodaxapi.HEDERA_CHAIN_KEY,
		WalletAddress: wallet.Hex(), Intent: p.Intent, RelayData: p.Relay}
}

func (v *Venue) insertIntent(ctx context.Context, p *Pending) error {
	err := v.DB.QueryRow(ctx, `INSERT INTO exec.sodax_intents (order_id, state, intent, relay_payload, price_out)
		VALUES ($1, $2, $3, $4, $5) RETURNING id, created_at`,
		p.Order.ID, StatePending, p.Intent, p.Relay, p.PriceOut).Scan(&p.IntentRow, &p.Since)
	if err != nil {
		return fmt.Errorf("sodax venue: insert intent: %w", err)
	}
	return nil
}

// Resumable lists settles a restart or an uncertain broadcast left behind; the hash may only be on the order.
func (v *Venue) Resumable(ctx context.Context) ([]Pending, error) {
	rows, err := v.DB.Query(ctx, `SELECT i.id, i.order_id, COALESCE(i.src_tx_hash, o.venue_ref), i.intent, i.relay_payload,
		i.price_out, i.created_at FROM exec.sodax_intents i JOIN exec.orders o ON o.id = i.order_id
		WHERE o.status IN ('submitted', 'unknown') AND i.state IN ($1, $2) AND i.intent IS NOT NULL
		AND COALESCE(i.src_tx_hash, o.venue_ref) IS NOT NULL`, StatePending, StateSubmitted)
	if err != nil {
		return nil, fmt.Errorf("sodax venue: resumable: %w", err)
	}
	pending, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Pending, error) {
		var p Pending
		err := row.Scan(&p.IntentRow, &p.Order.ID, &p.SrcTxHash, &p.Intent, &p.Relay, &p.PriceOut, &p.Since)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("sodax venue: resumable: %w", err)
	}
	return v.withOrders(ctx, pending)
}

func (v *Venue) withOrders(ctx context.Context, pending []Pending) ([]Pending, error) {
	for i := range pending {
		order, err := ledger.GetOrder(ctx, v.DB, pending[i].Order.ID)
		if err != nil {
			return nil, err
		}
		pending[i].Order = order
	}
	return pending, nil
}

func (v *Venue) recordSubmitted(ctx context.Context, p Pending) error {
	return pgx.BeginFunc(ctx, v.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE exec.sodax_intents SET src_tx_hash = $2, state = $3 WHERE id = $1`,
			p.IntentRow, p.SrcTxHash, StateSubmitted); err != nil {
			return fmt.Errorf("sodax venue: record submit: %w", err)
		}
		return ledger.SetVenueRef(ctx, tx, p.Order.ID, p.SrcTxHash)
	})
}

func (v *Venue) setState(ctx context.Context, id int64, state string, intentHash *string) error {
	_, err := v.DB.Exec(ctx, `UPDATE exec.sodax_intents SET state = $2, intent_hash = COALESCE($3, intent_hash),
		last_polled = now() WHERE id = $1`, id, state, intentHash)
	if err != nil {
		slog.Warn("sodax venue: set state", "intent", id, "err", err)
	}
	return err
}
