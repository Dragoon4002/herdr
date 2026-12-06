package fundtest

import (
	"context"
	"math/big"
	"slices"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/executor/fundlive"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/fund"
	"github.com/snehendu098/herdr/internal/settings"
)

var (
	VaultA = common.HexToAddress("0x00000000000000000000000000000000000000a1")
	VaultB = common.HexToAddress("0x00000000000000000000000000000000000000b2")
	USDC   = common.HexToAddress("0x0000000000000000000000000000000000000c01")
	NVDA   = common.HexToAddress("0x0000000000000000000000000000000000000c02")
)

type TradeCall struct {
	Vault, In, Out   common.Address
	AmountIn, MinOut *big.Int
	ID               common.Hash
}

type Chain struct {
	mu      sync.Mutex
	Vaults  []common.Address
	States  map[common.Address]fund.State
	Quoted  *big.Int
	Trades  []TradeCall
	Settled []common.Address
	Created []fund.CreateParams
	Invited map[common.Address][]common.Address
}

func (f *Chain) Address() common.Address {
	return common.HexToAddress("0x5262c1cC5a74ed6BDEFC2C6908C19B1A11af9133")
}

func (f *Chain) Funds(context.Context) ([]common.Address, error) { return f.Vaults, nil }

func (f *Chain) State(_ context.Context, v common.Address) (fund.State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.States[v], nil
}

func (f *Chain) Quote(context.Context, common.Address, common.Address, *big.Int) (*big.Int, error) {
	return f.Quoted, nil
}

func (f *Chain) Price(context.Context, common.Address) (*big.Int, time.Time, error) {
	return big.NewInt(135_00000000), time.Now(), nil
}

func (f *Chain) Trade(_ context.Context, vault, in, out common.Address, amountIn, minOut *big.Int, id common.Hash) (fund.TradeResult, error) {
	f.Trades = append(f.Trades, TradeCall{vault, in, out, amountIn, minOut, id})
	return fund.TradeResult{TxHash: "0xfeed", AmountOut: big.NewInt(73_000_000_000_000_000)}, nil
}

func (f *Chain) Settle(_ context.Context, v common.Address) (fund.SettleResult, error) {
	f.Settled = append(f.Settled, v)
	return fund.SettleResult{TxHash: "0x5e77", NavUSD: big.NewInt(1_000_00000000), SharePriceUSD: big.NewInt(1_00000000),
		Deposits: big.NewInt(1), Redemptions: big.NewInt(0)}, nil
}

func (f *Chain) CreateFund(_ context.Context, p fund.CreateParams) (common.Address, string, error) {
	f.Created = append(f.Created, p)
	return VaultB, "0xc4ea7e", nil
}

func (f *Chain) Investors(_ context.Context, v common.Address) ([]common.Address, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Invited[v], nil
}

func (f *Chain) SetInvestor(_ context.Context, v, investor common.Address, allowed bool) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Invited == nil {
		f.Invited = map[common.Address][]common.Address{}
	}
	kept := slices.DeleteFunc(slices.Clone(f.Invited[v]), func(a common.Address) bool { return a == investor })
	if allowed {
		kept = append(kept, investor)
	}
	f.Invited[v] = kept
	return "0x1a7e", nil
}

type Sync struct {
	Calls [][]string
	Err   error
}

func (s *Sync) Sync(_ context.Context, symbols []string) error {
	s.Calls = append(s.Calls, symbols)
	return s.Err
}

type Setting struct{ Vault string }

func (m *Setting) FundVault(context.Context) (string, error)      { return m.Vault, nil }
func (m *Setting) SetFundVault(_ context.Context, v string) error { m.Vault = v; return nil }

type StalePrices struct{}

func (StalePrices) Price(context.Context, string, []string) riskgate.Price {
	return riskgate.Price{Stale: true}
}

func Deployments() fund.Deployments {
	return fund.Deployments{ChainID: fund.TESTNET_CHAIN_ID, Tokens: []fund.Token{
		{Symbol: "hUSDC", Address: USDC.Hex(), Decimals: 6, Kind: "stable"},
		{Symbol: "hNVDA", Address: NVDA.Hex(), Decimals: 18, Kind: "stock"}}}
}

func VaultState(usdcUnits string, pending fund.Pending) fund.State {
	return fund.State{Holdings: []fund.Holding{{Symbol: "hUSDC", Address: USDC.Hex(), Decimals: 6, Units: usdcUnits}}, Pending: pending}
}

// One vault holding 1,000 hUSDC with nothing pending.
func NewDesk(pool *pgxpool.Pool) (*fundlive.Desk, *Chain, *Sync) {
	chain := &Chain{Vaults: []common.Address{VaultA}, Quoted: big.NewInt(74_000_000_000_000_000),
		States: map[common.Address]fund.State{VaultA: VaultState("1000000000", fund.NewPending(big.NewInt(0), big.NewInt(0), 0))}}
	syncer := &Sync{}
	return &fundlive.Desk{Chain: chain, Tokens: Deployments(), DB: pool, Setting: &Setting{}, Identity: fundlive.NoIdentity{},
		HCS: fundlive.NoHCS{}, Sync: syncer, Network: settings.Testnet, Now: time.Now, Background: context.Background()}, chain, syncer
}
