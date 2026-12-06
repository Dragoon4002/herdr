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
	"github.com/snehendu098/herdr/internal/money"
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

type expectation struct {
	to       *common.Address
	maxValue *big.Int
}

type Associator interface {
	EnsureAssociated(ctx context.Context, tokenID string) error
}

type Venue struct {
	API           *sodaxapi.Client
	Backend       hedera.Backend
	Signer        hedera.Signer
	Tokens        tokens.Registry
	Assoc         Associator
	DB            *pgxpool.Pool
	PollEvery     time.Duration
	SettleTimeout time.Duration
}

// Pending carries what settlement needs; it lives in memory because the schema keeps only the tx hash.
type Pending struct {
	IntentRow int64
	Order     ledger.Order
	SrcTxHash string
	Intent    json.RawMessage
	QuotedOut money.Amount
	PriceOut  string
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
	params, quoted, err := v.intentParams(ctx, order, in, out, slippageBps)
	if err != nil {
		return Pending{}, err
	}
	if err := v.ensureAllowance(ctx, in, params); err != nil {
		return Pending{}, err
	}
	return v.createAndBroadcast(ctx, order, params, money.FromUnits(quoted, out.Decimals), priceOut)
}

func (v *Venue) legs(order ledger.Order) (tokens.Token, tokens.Token, error) {
	in, okIn := v.Tokens[order.AssetIn]
	out, okOut := v.Tokens[order.AssetOut]
	if !okIn || !okOut {
		return tokens.Token{}, tokens.Token{}, fmt.Errorf("%w: %s→%s", ErrUnknownToken, order.AssetIn, order.AssetOut)
	}
	return in, out, nil
}

func (v *Venue) intentParams(ctx context.Context, order ledger.Order, in, out tokens.Token, slippageBps int64) (sodaxapi.IntentParams, *big.Int, error) {
	quotedRaw, err := v.API.Quote(ctx, in.EVMAddress, out.EVMAddress, order.Amount)
	if err != nil {
		return sodaxapi.IntentParams{}, nil, err
	}
	quoted, ok := new(big.Int).SetString(quotedRaw, 10)
	if !ok || quoted.Sign() <= 0 {
		return sodaxapi.IntentParams{}, nil, fmt.Errorf("%w: quote %q", sodaxapi.ErrUnexpected, quotedRaw)
	}
	deadline, err := v.API.Deadline(ctx, DEADLINE_OFFSET)
	if err != nil {
		return sodaxapi.IntentParams{}, nil, err
	}
	wallet, err := v.Signer.Address()
	if err != nil {
		return sodaxapi.IntentParams{}, nil, err
	}
	minOut := new(big.Int).Quo(new(big.Int).Mul(quoted, big.NewInt(BPS-slippageBps)), big.NewInt(BPS))
	return sodaxapi.NewHederaIntent(in.EVMAddress, out.EVMAddress, order.Amount, minOut.String(), deadline, wallet.Hex()), quoted, nil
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
	token := common.HexToAddress(in.EVMAddress)
	for _, tx := range txs {
		if _, err := v.broadcast(ctx, tx, expectation{to: &token, maxValue: new(big.Int)}); err != nil {
			return fmt.Errorf("sodax venue: approve: %w", err)
		}
	}
	return nil
}

func (v *Venue) createAndBroadcast(ctx context.Context, order ledger.Order, params sodaxapi.IntentParams, quoted money.Amount, priceOut string) (Pending, error) {
	created, err := v.API.CreateIntent(ctx, params)
	if err != nil {
		return Pending{}, err
	}
	p := Pending{Order: order, Intent: created.Intent, QuotedOut: quoted, PriceOut: priceOut}
	if p.IntentRow, err = v.insertIntent(ctx, order.ID); err != nil {
		return Pending{}, err
	}
	if p.SrcTxHash, err = v.broadcast(ctx, created.Tx, expectation{maxValue: v.nativeValue(order)}); err != nil {
		_ = v.setState(ctx, p.IntentRow, StateFailed, nil)
		return Pending{}, err
	}
	if err := v.recordSubmitted(ctx, p); err != nil {
		return Pending{}, err
	}
	return p, v.submitWithRetry(ctx, p, created.RelayData.Payload)
}

// Only a native HBAR input may carry value, capped at the order amount (weibar).
func (v *Venue) nativeValue(order ledger.Order) *big.Int {
	if v.Tokens[order.AssetIn].Native() {
		return hedera.TinybarToWeibar(order.Action().AmountIn().Units())
	}
	return new(big.Int)
}

func (v *Venue) broadcast(ctx context.Context, tx sodaxapi.EVMTx, want expectation) (string, error) {
	value, err := tx.ValueWei()
	if err != nil {
		return "", err
	}
	if err := v.check(tx, value, want); err != nil {
		return "", err
	}
	data, err := hexutil.Decode(tx.Data)
	if err != nil {
		return "", fmt.Errorf("sodax venue: tx data: %w", err)
	}
	receipt, err := hedera.Execute(ctx, v.Backend, v.Signer, hedera.Call{To: common.HexToAddress(tx.To), Data: data, Value: value})
	if err != nil {
		return "", err
	}
	return receipt.TxHash.Hex(), nil
}

func (v *Venue) check(tx sodaxapi.EVMTx, value *big.Int, want expectation) error {
	to := common.HexToAddress(tx.To)
	from, _ := v.Signer.Address()
	switch {
	case !common.IsHexAddress(tx.To):
		return fmt.Errorf("%w: bad to %q", ErrUnsafeTx, tx.To)
	case want.to != nil && to != *want.to:
		return fmt.Errorf("%w: to %s, expected %s", ErrUnsafeTx, to.Hex(), want.to.Hex())
	case value.Cmp(want.maxValue) > 0:
		return fmt.Errorf("%w: value %s exceeds %s", ErrUnsafeTx, value, want.maxValue)
	case tx.From != "" && common.HexToAddress(tx.From) != from:
		return fmt.Errorf("%w: from %s is not our wallet", ErrUnsafeTx, tx.From)
	}
	return nil
}

func (v *Venue) submitWithRetry(ctx context.Context, p Pending, relay string) error {
	wallet, _ := v.Signer.Address()
	req := sodaxapi.SubmitRequest{TxHash: p.SrcTxHash, SrcChainKey: sodaxapi.HEDERA_CHAIN_KEY,
		WalletAddress: wallet.Hex(), Intent: p.Intent, RelayData: relay}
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
	return fmt.Errorf("sodax venue: submit-tx: %w", err)
}

func (v *Venue) insertIntent(ctx context.Context, orderID int64) (int64, error) {
	var id int64
	err := v.DB.QueryRow(ctx, `INSERT INTO exec.sodax_intents (order_id, state) VALUES ($1, $2) RETURNING id`,
		orderID, StatePending).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("sodax venue: insert intent: %w", err)
	}
	return id, nil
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
