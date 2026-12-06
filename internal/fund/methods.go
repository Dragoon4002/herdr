package fund

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

var ErrNoEvent = errors.New("fund: receipt is missing the expected event")

type CreateParams struct {
	Name           string
	Symbol         string
	Executor       common.Address
	AllowedAssets  []common.Address
	TVLCap         *big.Int
	MaxTradeBps    uint16
	UAID           string
	DecisionsTopic string
}

type TradeResult struct {
	TxHash    string
	AmountOut *big.Int
}

type SettleResult struct {
	TxHash        string
	NavUSD        *big.Int
	SharePriceUSD *big.Int
	Deposits      *big.Int
	Redemptions   *big.Int
}

// Funds lists only vaults this key executes: the factory is shared, so another bench's fund must never become ours.
// ponytail: one eth_call per factory fund; index FundCreated logs if the factory grows large.
func (c *Client) Funds(ctx context.Context) ([]common.Address, error) {
	out, err := c.call(ctx, address(c.dep.Factory), "funds")
	if err != nil {
		return nil, err
	}
	var mine []common.Address
	for _, vault := range out[0].([]common.Address) {
		r := &reader{ctx: ctx, c: c, vault: vault}
		executor := read[common.Address](r, "executor")
		if r.err != nil {
			return nil, r.err
		}
		if executor == c.from {
			mine = append(mine, vault)
		}
	}
	return mine, nil
}

func (c *Client) Quote(ctx context.Context, tokenIn, tokenOut common.Address, amountIn *big.Int) (*big.Int, error) {
	out, err := c.call(ctx, address(c.dep.Venue), "quote", tokenIn, tokenOut, amountIn)
	if err != nil {
		return nil, err
	}
	return out[0].(*big.Int), nil
}

// Oracle price in USD with 8 decimals and its last update time.
func (c *Client) Price(ctx context.Context, token common.Address) (*big.Int, time.Time, error) {
	out, err := c.call(ctx, address(c.dep.Oracle), "price", token)
	if err != nil {
		return nil, time.Time{}, err
	}
	return out[0].(*big.Int), time.Unix(out[1].(*big.Int).Int64(), 0), nil
}

func (c *Client) Trade(ctx context.Context, vault, tokenIn, tokenOut common.Address, amountIn, minOut *big.Int, decisionID common.Hash) (TradeResult, error) {
	receipt, err := c.send(ctx, vault, "trade", tokenIn, tokenOut, amountIn, minOut, decisionID)
	if err != nil {
		return TradeResult{}, err
	}
	fields, err := findEvent(receipt, "Traded")
	if err != nil {
		return TradeResult{TxHash: receipt.TxHash.Hex()}, err
	}
	return TradeResult{TxHash: receipt.TxHash.Hex(), AmountOut: fields[3].(*big.Int)}, nil
}

func (c *Client) Settle(ctx context.Context, vault common.Address) (SettleResult, error) {
	receipt, err := c.send(ctx, vault, "settle")
	if err != nil {
		return SettleResult{}, err
	}
	f, err := findEvent(receipt, "Settled")
	if err != nil {
		return SettleResult{TxHash: receipt.TxHash.Hex()}, err
	}
	return SettleResult{TxHash: receipt.TxHash.Hex(), NavUSD: f[0].(*big.Int), SharePriceUSD: f[1].(*big.Int),
		Deposits: f[2].(*big.Int), Redemptions: f[3].(*big.Int)}, nil
}

func (c *Client) Investors(ctx context.Context, vault common.Address) ([]common.Address, error) {
	out, err := c.call(ctx, vault, "investors")
	if err != nil {
		return nil, err
	}
	return out[0].([]common.Address), nil
}

func (c *Client) SetInvestor(ctx context.Context, vault, investor common.Address, allowed bool) (string, error) {
	receipt, err := c.send(ctx, vault, "setInvestor", investor, allowed)
	if err != nil {
		return "", err
	}
	return receipt.TxHash.Hex(), nil
}

func (c *Client) CreateFund(ctx context.Context, p CreateParams) (common.Address, string, error) {
	receipt, err := c.send(ctx, address(c.dep.Factory), "createFund", p.Name, p.Symbol, p.Executor,
		p.AllowedAssets, p.TVLCap, p.MaxTradeBps, p.UAID, p.DecisionsTopic)
	if err != nil {
		return common.Address{}, "", err
	}
	id := ABI.Events["FundCreated"].ID
	for _, log := range receipt.Logs {
		if len(log.Topics) > 1 && log.Topics[0] == id {
			return common.BytesToAddress(log.Topics[1].Bytes()), receipt.TxHash.Hex(), nil
		}
	}
	return common.Address{}, receipt.TxHash.Hex(), ErrNoEvent
}

// Indexed fields live in topics, so callers index only the non-indexed ones, in declaration order.
func findEvent(receipt *types.Receipt, name string) ([]any, error) {
	ev := ABI.Events[name]
	for _, log := range receipt.Logs {
		if len(log.Topics) == 0 || log.Topics[0] != ev.ID {
			continue
		}
		fields, err := ev.Inputs.NonIndexed().Unpack(log.Data)
		if err != nil {
			return nil, fmt.Errorf("fund: decode %s: %w", name, err)
		}
		return fields, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrNoEvent, name)
}
