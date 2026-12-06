package fundlive

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/executor/engine"
	"github.com/snehendu098/herdr/internal/fund"
	"github.com/snehendu098/herdr/internal/money"
	"github.com/snehendu098/herdr/internal/settings"
)

var (
	ErrNoFund       = errors.New("fundlive: no fund vault configured or created yet")
	ErrUnknownFund  = errors.New("fundlive: vault is not a fund of this factory")
	ErrInvalidFund  = errors.New("fundlive: invalid fund")
	ErrPriceSync    = errors.New("fundlive: oracle price sync failed")
	ErrUnknownToken = errors.New("fundlive: token not in deployments")
	ErrBadInvestor  = errors.New("fundlive: investor must be a non-zero 0x address")
)

type Chain interface {
	Address() common.Address
	Funds(ctx context.Context) ([]common.Address, error)
	State(ctx context.Context, vault common.Address) (fund.State, error)
	Quote(ctx context.Context, tokenIn, tokenOut common.Address, amountIn *big.Int) (*big.Int, error)
	Price(ctx context.Context, token common.Address) (*big.Int, time.Time, error)
	Trade(ctx context.Context, vault, tokenIn, tokenOut common.Address, amountIn, minOut *big.Int, decisionID common.Hash) (fund.TradeResult, error)
	Settle(ctx context.Context, vault common.Address) (fund.SettleResult, error)
	CreateFund(ctx context.Context, p fund.CreateParams) (common.Address, string, error)
	Investors(ctx context.Context, vault common.Address) ([]common.Address, error)
	SetInvestor(ctx context.Context, vault, investor common.Address, allowed bool) (string, error)
}

type IdentityProvider interface {
	Ensure(ctx context.Context, fundName string) (uaid, decisionsTopic string, err error)
}

type HCSPublisher interface {
	Publish(ctx context.Context, topicID string, msg any) error
}

// Oracle prices are posted just in time, so every trade and settle syncs them first.
type PriceSyncer interface {
	Sync(ctx context.Context, symbols []string) error
}

type VaultSetting interface {
	FundVault(ctx context.Context) (string, error)
	SetFundVault(ctx context.Context, vault string) error
}

type NoIdentity struct{}

func (NoIdentity) Ensure(context.Context, string) (string, string, error) { return "", "", nil }

type NoHCS struct{}

func (NoHCS) Publish(context.Context, string, any) error { return nil }

type Desk struct {
	Chain    Chain
	Tokens   fund.Deployments
	DB       *pgxpool.Pool
	Setting  VaultSetting
	Identity IdentityProvider
	HCS      HCSPublisher
	Sync     PriceSyncer
	Network  settings.Network
	Now      func() time.Time
	// HCS writes outlive the request that triggered them.
	Background context.Context
}

func (d *Desk) ActiveVault(ctx context.Context) (common.Address, error) {
	saved, err := d.Setting.FundVault(ctx)
	if err != nil {
		return common.Address{}, err
	}
	if common.IsHexAddress(saved) {
		return common.HexToAddress(saved), nil
	}
	funds, err := d.Chain.Funds(ctx)
	if err != nil {
		return common.Address{}, err
	}
	if len(funds) == 0 {
		return common.Address{}, ErrNoFund
	}
	return funds[0], nil
}

func (d *Desk) Ready(ctx context.Context) error {
	if _, err := d.ActiveVault(ctx); err != nil {
		return fmt.Errorf("%w: %v", engine.ErrLiveUnavailable, err)
	}
	return nil
}

func (d *Desk) Balances(ctx context.Context) (map[string]money.Amount, error) {
	vault, err := d.ActiveVault(ctx)
	if err != nil {
		return nil, err
	}
	state, err := d.Chain.State(ctx, vault)
	if err != nil {
		return nil, err
	}
	held := map[string]money.Amount{}
	for _, h := range state.Holdings {
		units, ok := new(big.Int).SetString(h.Units, 10)
		if ok && h.Symbol != "" {
			held[h.Symbol] = money.FromUnits(units, h.Decimals)
		}
	}
	return held, nil
}

func (d *Desk) token(symbol string) (fund.Token, error) {
	t, ok := d.Tokens.Token(symbol)
	if !ok {
		return fund.Token{}, fmt.Errorf("%w: %s", ErrUnknownToken, symbol)
	}
	return t, nil
}

// The cash leg is pinned at 1 USD on-chain, so only the other legs need fresh prices.
func (d *Desk) syncPrices(ctx context.Context, symbols ...string) error {
	var need []string
	for _, s := range symbols {
		if s != fund.CASH_SYMBOL && s != "" {
			need = append(need, s)
		}
	}
	if len(need) == 0 {
		return nil
	}
	if err := d.Sync.Sync(ctx, need); err != nil {
		d.publishSyncFailure(ctx, need, err)
		return fmt.Errorf("%w for %s: %v", ErrPriceSync, strings.Join(need, ","), err)
	}
	return nil
}
