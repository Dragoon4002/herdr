package fund

import (
	"context"
	"math/big"

	"github.com/ethereum/go-ethereum/common"

	"github.com/snehendu098/herdr/internal/money"
)

const (
	SHARE_DECIMALS = 18
	USDC_DECIMALS  = 6
)

type Holding struct {
	Symbol   string `json:"symbol"`
	Address  string `json:"address"`
	Decimals uint8  `json:"decimals"`
	Units    string `json:"units"`
	Amount   string `json:"amount"`
	ValueUSD string `json:"value_usd"`
}

type Pending struct {
	DepositUSDC  string `json:"deposit_usdc"`
	RedeemShares string `json:"redeem_shares"`
	Investors    int64  `json:"investors"`
	any          bool
}

func (p Pending) Any() bool { return p.any }

type State struct {
	Vault          string    `json:"vault"`
	Name           string    `json:"name"`
	Symbol         string    `json:"symbol"`
	NAVUSD         string    `json:"nav_usd"`
	SharePriceUSD  string    `json:"share_price_usd"`
	TVLCap         string    `json:"tvl_cap_usdc"`
	MaxTradeBps    uint16    `json:"max_trade_bps"`
	Holdings       []Holding `json:"holdings"`
	Pending        Pending   `json:"pending"`
	Paused         bool      `json:"paused"`
	Executor       string    `json:"executor"`
	Manager        string    `json:"manager"`
	UAID           string    `json:"uaid"`
	DecisionsTopic string    `json:"decisions_topic"`
}

// reader keeps the first error so a dozen view calls read as straight-line code.
type reader struct {
	ctx   context.Context
	c     *Client
	vault common.Address
	err   error
}

func read[T any](r *reader, method string) T {
	var zero T
	if r.err != nil {
		return zero
	}
	out, err := r.c.call(r.ctx, r.vault, method)
	if err != nil {
		r.err = err
		return zero
	}
	return out[0].(T)
}

func (c *Client) State(ctx context.Context, vault common.Address) (State, error) {
	r := &reader{ctx: ctx, c: c, vault: vault}
	s := State{Vault: vault.Hex(), Name: read[string](r, "name"), Symbol: read[string](r, "symbol"),
		NAVUSD: usd(read[*big.Int](r, "navUsd")), SharePriceUSD: usd(read[*big.Int](r, "sharePriceUsd")),
		TVLCap: format(read[*big.Int](r, "tvlCap"), USDC_DECIMALS), MaxTradeBps: read[uint16](r, "maxTradeBps"),
		Paused: read[bool](r, "paused"), Executor: read[common.Address](r, "executor").Hex(),
		Manager: read[common.Address](r, "manager").Hex(), UAID: read[string](r, "uaid"),
		DecisionsTopic: read[string](r, "decisionsTopic")}
	if r.err != nil {
		return State{}, r.err
	}
	var err error
	if s.Holdings, err = c.holdings(ctx, vault); err != nil {
		return State{}, err
	}
	s.Pending, err = c.pending(ctx, vault)
	return s, err
}

func (c *Client) holdings(ctx context.Context, vault common.Address) ([]Holding, error) {
	out, err := c.call(ctx, vault, "holdings")
	if err != nil {
		return nil, err
	}
	tokens, balances, values := out[0].([]common.Address), out[1].([]*big.Int), out[2].([]*big.Int)
	held := make([]Holding, 0, len(tokens))
	for i, addr := range tokens {
		t, _ := c.dep.TokenAt(addr.Hex())
		held = append(held, Holding{Symbol: t.Symbol, Address: addr.Hex(), Decimals: t.Decimals,
			Units: balances[i].String(), Amount: format(balances[i], t.Decimals), ValueUSD: usd(values[i])})
	}
	return held, nil
}

func (c *Client) pending(ctx context.Context, vault common.Address) (Pending, error) {
	out, err := c.call(ctx, vault, "pendingTotals")
	if err != nil {
		return Pending{}, err
	}
	deposit, redeem, investors := out[0].(*big.Int), out[1].(*big.Int), out[2].(*big.Int)
	return NewPending(deposit, redeem, investors.Int64()), nil
}

func NewPending(depositUSDC, redeemShares *big.Int, investors int64) Pending {
	return Pending{DepositUSDC: format(depositUSDC, USDC_DECIMALS), RedeemShares: format(redeemShares, SHARE_DECIMALS),
		Investors: investors, any: depositUSDC.Sign() > 0 || redeemShares.Sign() > 0}
}

func usd(v *big.Int) string { return format(v, USD_DECIMALS) }

func format(v *big.Int, decimals uint8) string {
	if v == nil {
		return "0"
	}
	return money.FromUnits(v, decimals).String()
}
