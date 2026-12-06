package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/executor/audit"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/executor/venues/saucerswapv2"
	sodaxvenue "github.com/snehendu098/herdr/internal/executor/venues/sodax"
	"github.com/snehendu098/herdr/internal/executor/wallet"
	"github.com/snehendu098/herdr/internal/hedera"
	"github.com/snehendu098/herdr/internal/money"
	sodaxapi "github.com/snehendu098/herdr/internal/sodax"
)

const HBAR_DECIMALS = 8

var ErrNoAccount = errors.New("engine: wallet has no Hedera account yet (fund the EVM address first)")

type Live struct {
	Wallet        *wallet.Wallet
	Mirror        hedera.Mirror
	SodaxBase     *sodaxapi.Client
	DB            *pgxpool.Pool
	Background    context.Context
	SettleTimeout time.Duration
	// Read per use so settings changes apply without restart.
	RPCURL   func(context.Context) (string, error)
	SODAXKey func(context.Context) (string, error)

	mu       sync.Mutex
	native   *hedera.Native
	evm      *ethclient.Client
	evmURL   string
	settling sync.Map
}

func (l *Live) backend(ctx context.Context) (hedera.Backend, error) {
	url, err := l.RPCURL(ctx)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.evm != nil && url == l.evmURL {
		return l.evm, nil
	}
	evm, err := hedera.Dial(ctx, url)
	if err != nil {
		return nil, err
	}
	if l.evm != nil {
		l.evm.Close()
	}
	l.evm, l.evmURL = evm, url
	return evm, nil
}

func (l *Live) sodax(ctx context.Context) (*sodaxapi.Client, error) {
	key, err := l.SODAXKey(ctx)
	return &sodaxapi.Client{BaseURL: l.SodaxBase.BaseURL, APIKey: key, HTTP: l.SodaxBase.HTTP}, err
}

func (l *Live) Ready(ctx context.Context) error {
	if _, err := l.backend(ctx); err != nil {
		return fmt.Errorf("%w: %v", ErrLiveUnavailable, err)
	}
	if !l.Wallet.Unlocked() {
		return fmt.Errorf("%w: %v", ErrLiveUnavailable, wallet.ErrLocked)
	}
	_, err := l.accountID(ctx)
	return err
}

// Generated wallets get an account id only once funded (HIP-583), so resolve it lazily.
func (l *Live) accountID(ctx context.Context) (string, error) {
	info, err := l.Wallet.Info(ctx)
	if err != nil || info.AccountID != "" {
		return info.AccountID, err
	}
	account, err := l.Mirror.Account(ctx, info.EVMAddress)
	if errors.Is(err, hedera.ErrNotFound) {
		return "", ErrNoAccount
	}
	if err != nil {
		return "", err
	}
	return account.Account, l.Wallet.SetAccountID(ctx, account.Account)
}

func (l *Live) Balances(ctx context.Context) (map[string]money.Amount, error) {
	id, err := l.accountID(ctx)
	if err != nil {
		return nil, err
	}
	account, err := l.Mirror.Account(ctx, id)
	if err != nil {
		return nil, err
	}
	held, err := l.Mirror.TokenBalances(ctx, id)
	if err != nil {
		return nil, err
	}
	reg, err := tokens.Load(ctx, l.DB)
	if err != nil {
		return nil, err
	}
	return balancesBySymbol(account.Balance.Balance, held, reg), nil
}

func balancesBySymbol(tinybar int64, held []hedera.TokenBalance, reg tokens.Registry) map[string]money.Amount {
	bySymbol := map[string]money.Amount{tokens.HBAR: money.FromUnits(big.NewInt(tinybar), HBAR_DECIMALS)}
	byID := map[string]tokens.Token{}
	for _, t := range reg {
		byID[t.TokenID] = t
	}
	for _, b := range held {
		if t, ok := byID[b.TokenID]; ok {
			bySymbol[t.Symbol] = money.FromUnits(big.NewInt(b.Balance), t.Decimals)
		}
	}
	return bySymbol
}

func (l *Live) EnsureAssociated(ctx context.Context, tokenID string) error {
	id, err := l.accountID(ctx)
	if err != nil {
		return err
	}
	if ok, err := l.Mirror.Associated(ctx, id, tokenID); err != nil || ok {
		return err
	}
	native, err := l.Native(ctx)
	if err != nil {
		return err
	}
	return native.Associate(ctx, id, []string{tokenID})
}

func (l *Live) Native(ctx context.Context) (*hedera.Native, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.native != nil {
		return l.native, nil
	}
	id, err := l.accountID(ctx)
	if err != nil {
		return nil, err
	}
	pub, signer, err := l.Wallet.HederaOperator()
	if err != nil {
		return nil, err
	}
	l.native, err = hedera.NewNative(id, pub, signer)
	return l.native, err
}

func (l *Live) AuditPublisher() (audit.Publisher, error) {
	ctx, cancel := context.WithTimeout(l.Background, AUDIT_TIMEOUT)
	defer cancel()
	return l.Native(ctx)
}

func (l *Live) Execute(ctx context.Context, order ledger.Order, slippageBps int64, pxOut string) error {
	reg, err := tokens.Load(ctx, l.DB)
	if err != nil {
		return err
	}
	switch order.Venue {
	case trade.VenueSaucerSwap:
		return l.swapSaucer(ctx, order, reg, slippageBps, pxOut)
	case trade.VenueSodax:
		return l.swapSodax(ctx, order, reg, slippageBps, pxOut)
	}
	return fmt.Errorf("engine: live venue %s not supported", order.Venue)
}

func (l *Live) swapSaucer(ctx context.Context, order ledger.Order, reg tokens.Registry, slippageBps int64, pxOut string) error {
	evm, err := l.backend(ctx)
	if err != nil {
		return err
	}
	res, err := saucerswapv2.New(evm, l.Wallet, reg, l).Swap(ctx, order.AssetIn, order.AssetOut, order.Action().AmountIn().Units(), slippageBps)
	if err != nil {
		return err
	}
	fill := ledger.Fill{QtyOut: money.FromUnits(res.AmountOut, reg[order.AssetOut].Decimals), Price: pxOut, TxID: res.TxHash}
	err = pgx.BeginFunc(ctx, l.DB, func(tx pgx.Tx) error {
		return ledger.ApplyFill(ctx, tx, order, fill, policy.SourceLineage(order.Source))
	})
	if err != nil {
		return &hedera.UncertainError{TxHash: res.TxHash, Err: err}
	}
	return nil
}

// SODAX settles asynchronously: submit now, poll in the background until solved, failed or timed out.
func (l *Live) swapSodax(ctx context.Context, order ledger.Order, reg tokens.Registry, slippageBps int64, pxOut string) error {
	venue, err := l.sodaxVenue(ctx, reg)
	if err != nil {
		return err
	}
	pending, err := venue.Submit(ctx, order, slippageBps, pxOut)
	if err != nil {
		return err
	}
	l.settle(venue, pending)
	return nil
}

func (l *Live) sodaxVenue(ctx context.Context, reg tokens.Registry) (*sodaxvenue.Venue, error) {
	evm, err := l.backend(ctx)
	if err != nil {
		return nil, err
	}
	api, err := l.sodax(ctx)
	return &sodaxvenue.Venue{API: api, Backend: evm, Signer: l.Wallet, Tokens: reg, Assoc: l, Chain: l, DB: l.DB,
		SettleTimeout: l.SettleTimeout}, err
}

// One settle goroutine per intent row, whether started by a trade, a restart, or reconciliation.
func (l *Live) settle(venue *sodaxvenue.Venue, p sodaxvenue.Pending) {
	if _, running := l.settling.LoadOrStore(p.IntentRow, true); running {
		return
	}
	go func() {
		defer l.settling.Delete(p.IntentRow)
		if err := venue.Settle(l.Background, p); err != nil {
			slog.Error("engine: sodax settle", "order", p.Order.ID, "err", err)
		}
	}()
}

func (l *Live) ResumeSettles(ctx context.Context) error {
	reg, err := tokens.Load(ctx, l.DB)
	if err != nil {
		return err
	}
	pending, listErr := (&sodaxvenue.Venue{DB: l.DB}).Resumable(ctx)
	if len(pending) == 0 {
		return listErr
	}
	venue, err := l.sodaxVenue(ctx, reg)
	if err != nil {
		return err
	}
	for _, p := range pending {
		l.settle(venue, p)
	}
	return listErr
}

func (l *Live) Received(ctx context.Context, token tokens.Token, since time.Time) (*big.Int, error) {
	id, err := l.accountID(ctx)
	if err != nil {
		return nil, err
	}
	return l.Mirror.Credits(ctx, id, token.TokenID, sodaxvenue.ASSET_MANAGER_ACCOUNT, since)
}

func (l *Live) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.native != nil {
		_ = l.native.Close()
	}
	if l.evm != nil {
		l.evm.Close()
	}
}
