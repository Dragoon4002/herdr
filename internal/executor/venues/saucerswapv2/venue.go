package saucerswapv2

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"

	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/hedera"
)

const (
	DEADLINE_WINDOW = 5 * time.Minute
)

var (
	ROUTER    = common.HexToAddress(mustEntity("0.0.3949434"))
	QUOTER    = common.HexToAddress(mustEntity("0.0.3949424"))
	FEE_TIERS = []uint32{500, 1500, 3000, 10000}

	// Also covers RPCs that refuse QuoterV2 (Hashio): never swap without minOut.
	ErrQuoteUnavailable = errors.New("saucerswapv2: quote_unavailable")
	ErrUnknownToken     = errors.New("saucerswapv2: unknown token")
)

type Associator interface {
	EnsureAssociated(ctx context.Context, tokenID string) error
}

type Venue struct {
	Backend hedera.Backend
	Signer  hedera.Signer
	Tokens  tokens.Registry
	Assoc   Associator
	Now     func() time.Time
}

type Quote struct {
	AmountOut *big.Int
	Fee       uint32
	Path      []byte
}

type Result struct {
	TxHash    string
	AmountOut *big.Int
}

func New(b hedera.Backend, s hedera.Signer, reg tokens.Registry, assoc Associator) *Venue {
	return &Venue{Backend: b, Signer: s, Tokens: reg, Assoc: assoc, Now: time.Now}
}

func mustEntity(id string) string {
	addr, err := tokens.EntityAddress(id)
	if err != nil {
		panic(err)
	}
	return addr
}

// Pools exist only for some fee tiers, so every tier is quoted and the best output wins.
func (v *Venue) Quote(ctx context.Context, in, out string, amountIn *big.Int) (Quote, error) {
	tokenIn, tokenOut, err := v.legs(in, out)
	if err != nil {
		return Quote{}, err
	}
	best, lastErr := v.bestTier(ctx, tokenIn, tokenOut, amountIn)
	if best.Path == nil {
		return Quote{}, fmt.Errorf("%w: %s→%s: %v", ErrQuoteUnavailable, in, out, lastErr)
	}
	return best, nil
}

func (v *Venue) bestTier(ctx context.Context, tokenIn, tokenOut common.Address, amountIn *big.Int) (Quote, error) {
	best := Quote{AmountOut: new(big.Int)}
	var lastErr error
	for _, fee := range FEE_TIERS {
		path := encodePath(tokenIn, fee, tokenOut)
		amount, err := v.quotePath(ctx, path, amountIn)
		if err != nil {
			lastErr = err
			continue
		}
		if amount.Cmp(best.AmountOut) > 0 {
			best = Quote{AmountOut: amount, Fee: fee, Path: path}
		}
	}
	return best, lastErr
}

func (v *Venue) quotePath(ctx context.Context, path []byte, amountIn *big.Int) (*big.Int, error) {
	data, err := methods["quoteExactInput"].Inputs.Pack(path, amountIn)
	if err != nil {
		return nil, err
	}
	raw, err := hedera.ReadCall(ctx, v.Backend, hedera.Call{To: QUOTER, Data: append(methods["quoteExactInput"].ID, data...)})
	if err != nil {
		return nil, err
	}
	outs, err := methods["quoteExactInput"].Outputs.Unpack(raw)
	if err != nil || len(outs) == 0 {
		return nil, fmt.Errorf("saucerswapv2: decode quote: %w", err)
	}
	return outs[0].(*big.Int), nil
}

// HBAR legs route through WHBAR in the path; the router wraps/unwraps around the swap.
func (v *Venue) legs(in, out string) (common.Address, common.Address, error) {
	tokenIn, okIn := v.Tokens[pathSymbol(in)]
	tokenOut, okOut := v.Tokens[pathSymbol(out)]
	if !okIn || !okOut || tokenIn.TokenID == "" || tokenOut.TokenID == "" {
		return common.Address{}, common.Address{}, fmt.Errorf("%w: %s→%s", ErrUnknownToken, in, out)
	}
	return common.HexToAddress(tokenIn.EVMAddress), common.HexToAddress(tokenOut.EVMAddress), nil
}

func pathSymbol(symbol string) string {
	if symbol == tokens.HBAR {
		return tokens.WHBAR
	}
	return symbol
}

func (v *Venue) Swap(ctx context.Context, in, out string, amountIn *big.Int, slippageBps int64) (Result, error) {
	if err := v.ensureReceivable(ctx, out); err != nil {
		return Result{}, err
	}
	quote, err := v.Quote(ctx, in, out, amountIn)
	if err != nil {
		return Result{}, err
	}
	if err := v.ensureAllowance(ctx, in, amountIn); err != nil {
		return Result{}, err
	}
	call, err := v.swapCall(in, out, quote.Path, amountIn, trade.MinOut(quote.AmountOut, slippageBps))
	if err != nil {
		return Result{}, err
	}
	receipt, err := hedera.Execute(ctx, v.Backend, v.Signer, call)
	if err != nil {
		return Result{}, err
	}
	got, err := v.received(receipt, out)
	return Result{TxHash: receipt.TxHash.Hex(), AmountOut: got}, err
}

func (v *Venue) ensureReceivable(ctx context.Context, out string) error {
	token, ok := v.Tokens[out]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownToken, out)
	}
	if token.Native() {
		return nil
	}
	return v.Assoc.EnsureAssociated(ctx, token.TokenID)
}

func (v *Venue) ensureAllowance(ctx context.Context, in string, amount *big.Int) error {
	if in == tokens.HBAR {
		return nil
	}
	owner, err := v.Signer.Address()
	if err != nil {
		return err
	}
	token := common.HexToAddress(v.Tokens[in].EVMAddress)
	current, err := v.allowance(ctx, token, owner)
	if err != nil || current.Cmp(amount) >= 0 {
		return err
	}
	data, _ := methods["approve"].Inputs.Pack(ROUTER, amount)
	_, err = hedera.Execute(ctx, v.Backend, v.Signer, hedera.Call{To: token, Data: append(methods["approve"].ID, data...)})
	return err
}

func (v *Venue) allowance(ctx context.Context, token, owner common.Address) (*big.Int, error) {
	data, _ := methods["allowance"].Inputs.Pack(owner, ROUTER)
	raw, err := hedera.ReadCall(ctx, v.Backend, hedera.Call{To: token, Data: append(methods["allowance"].ID, data...)})
	if err != nil {
		return nil, err
	}
	outs, err := methods["allowance"].Outputs.Unpack(raw)
	if err != nil || len(outs) == 0 {
		return nil, fmt.Errorf("saucerswapv2: decode allowance: %w", err)
	}
	return outs[0].(*big.Int), nil
}

func (v *Venue) swapCall(in, out string, path []byte, amountIn, minOut *big.Int) (hedera.Call, error) {
	owner, err := v.Signer.Address()
	if err != nil {
		return hedera.Call{}, err
	}
	recipient := owner
	if out == tokens.HBAR {
		recipient = ROUTER
	}
	deadline := big.NewInt(v.Now().Add(DEADLINE_WINDOW).Unix())
	swap, err := pack("exactInput", exactInputParams{path, recipient, deadline, amountIn, minOut})
	if err != nil {
		return hedera.Call{}, err
	}
	return v.wrapNative(in, out, swap, amountIn, minOut, owner)
}

func (v *Venue) wrapNative(in, out string, swap []byte, amountIn, minOut *big.Int, owner common.Address) (hedera.Call, error) {
	switch {
	case in == tokens.HBAR:
		refund, _ := pack("refundETH")
		data, err := pack("multicall", [][]byte{swap, refund})
		return hedera.Call{To: ROUTER, Data: data, Value: hedera.TinybarToWeibar(amountIn)}, err
	case out == tokens.HBAR:
		unwrap, _ := pack("unwrapWHBAR", minOut, owner)
		data, err := pack("multicall", [][]byte{swap, unwrap})
		return hedera.Call{To: ROUTER, Data: data}, err
	}
	return hedera.Call{To: ROUTER, Data: swap}, nil
}

func pack(method string, args ...any) ([]byte, error) {
	data, err := methods[method].Inputs.Pack(args...)
	if err != nil {
		return nil, fmt.Errorf("saucerswapv2: pack %s: %w", method, err)
	}
	return append(append([]byte{}, methods[method].ID...), data...), nil
}

// HBAR out is the WHBAR the pool paid the router before unwrapping; a mined swap with no such log is uncertain.
func (v *Venue) received(receipt *types.Receipt, out string) (*big.Int, error) {
	token, to := v.payout(out)
	total := new(big.Int)
	for _, log := range receipt.Logs {
		if log.Address == token && len(log.Topics) == 3 && log.Topics[0] == TRANSFER_TOPIC &&
			common.BytesToAddress(log.Topics[2].Bytes()) == to {
			total.Add(total, new(big.Int).SetBytes(log.Data))
		}
	}
	if total.Sign() == 0 {
		return nil, &hedera.UncertainError{TxHash: receipt.TxHash.Hex(), Err: errors.New("no payout transfer in receipt")}
	}
	return total, nil
}

func (v *Venue) payout(out string) (common.Address, common.Address) {
	if out == tokens.HBAR {
		return common.HexToAddress(v.Tokens[tokens.WHBAR].EVMAddress), ROUTER
	}
	owner, _ := v.Signer.Address()
	return common.HexToAddress(v.Tokens[out].EVMAddress), owner
}
