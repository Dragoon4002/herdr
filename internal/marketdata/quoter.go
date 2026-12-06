package marketdata

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
)

const (
	// QuoterV2 is contract 0.0.3949424 on Hedera mainnet.
	QUOTER_V2_ADDRESS = "0x00000000000000000000000000000000003c4370"
	// keccak("quoteExactInputSingle((address,address,uint256,uint24,uint160))")[:4]
	QUOTE_EXACT_INPUT_SINGLE = "0xc6a5026a"
	ABI_WORD_HEX             = 64
	NO_PRICE_LIMIT           = 0
)

var errBadRPCResult = errors.New("rpc: malformed eth_call result")

type Quoter struct {
	RPCURL  string
	Address string
	HTTP    *http.Client
}

func (q *Quoter) QuoteExactInputSingle(ctx context.Context, tokenIn, tokenOut string, amountIn *big.Int, fee int) (*big.Int, error) {
	data := QUOTE_EXACT_INPUT_SINGLE + addressWord(tokenIn) + addressWord(tokenOut) +
		uintWord(amountIn) + uintWord(big.NewInt(int64(fee))) + uintWord(big.NewInt(NO_PRICE_LIMIT))
	result, err := q.ethCall(ctx, data)
	if err != nil {
		return nil, err
	}
	hexResult := strings.TrimPrefix(result, "0x")
	if len(hexResult) < ABI_WORD_HEX {
		return nil, errBadRPCResult
	}
	amountOut, ok := new(big.Int).SetString(hexResult[:ABI_WORD_HEX], 16)
	if !ok {
		return nil, errBadRPCResult
	}
	return amountOut, nil
}

func (q *Quoter) ethCall(ctx context.Context, data string) (string, error) {
	call := map[string]string{"to": q.Address, "data": data}
	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "eth_call", "params": []any{call, "latest"}}
	var resp struct {
		Result string
		Error  *struct{ Message string }
	}
	if err := postJSON(ctx, q.HTTP, q.RPCURL, req, &resp); err != nil {
		return "", fmt.Errorf("quoter: %w", err)
	}
	if resp.Error != nil {
		return "", fmt.Errorf("quoter: %s", resp.Error.Message)
	}
	return resp.Result, nil
}

func addressWord(address string) string {
	return leftPad(strings.ToLower(strings.TrimPrefix(address, "0x")))
}

func uintWord(n *big.Int) string { return leftPad(n.Text(16)) }

func leftPad(hex string) string { return strings.Repeat("0", ABI_WORD_HEX-len(hex)) + hex }
