package marketdata

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"

	"github.com/snehendu098/herdr/internal/settings"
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

// Setting resolves a user-configurable value (RPC url, API key) at the moment of use.
type Setting func(context.Context) (string, error)

type Quoter struct {
	RPC     Setting
	Address string
	HTTP    *http.Client
}

func (q *Quoter) QuoteExactInputSingle(ctx context.Context, tokenIn, tokenOut string, amountIn *big.Int, fee int) (*big.Int, error) {
	data := QUOTE_EXACT_INPUT_SINGLE + addressWord(tokenIn) + addressWord(tokenOut) +
		uintWord(amountIn) + uintWord(big.NewInt(int64(fee))) + uintWord(big.NewInt(NO_PRICE_LIMIT))
	result, err := ethCall(ctx, q.HTTP, q.RPC, q.Address, data)
	if err != nil {
		return nil, err
	}
	return abiWord(result, 0)
}

func abiWord(result string, index int) (*big.Int, error) {
	hexResult := strings.TrimPrefix(result, "0x")
	start := index * ABI_WORD_HEX
	if len(hexResult) < start+ABI_WORD_HEX {
		return nil, errBadRPCResult
	}
	word, ok := new(big.Int).SetString(hexResult[start:start+ABI_WORD_HEX], 16)
	if !ok {
		return nil, errBadRPCResult
	}
	return word, nil
}

func ethCall(ctx context.Context, client *http.Client, rpc Setting, to, data string) (string, error) {
	rpcURL, err := rpc(ctx)
	if err != nil {
		return "", fmt.Errorf("eth_call %s: rpc setting: %w", to, err)
	}
	call := map[string]string{"to": to, "data": data}
	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "eth_call", "params": []any{call, "latest"}}
	var resp struct {
		Result string
		Error  *struct{ Message string }
	}
	if err := postJSON(ctx, client, rpcURL, req, &resp); err != nil {
		return "", fmt.Errorf("eth_call %s: %s", to, redactURL(err.Error(), rpcURL))
	}
	if resp.Error != nil {
		return "", fmt.Errorf("eth_call %s: %s", to, resp.Error.Message)
	}
	return resp.Result, nil
}

// RPC providers embed API keys in the url path or query; errors must never carry them.
func redactURL(message, rawURL string) string {
	message = strings.ReplaceAll(message, rawURL, settings.Mask(rawURL))
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return message
	}
	for _, secret := range []string{parsed.RawQuery, parsed.EscapedPath()} {
		if len(secret) > 1 {
			message = strings.ReplaceAll(message, secret, "…")
		}
	}
	return message
}

func addressWord(address string) string {
	return leftPad(strings.ToLower(strings.TrimPrefix(address, "0x")))
}

func uintWord(n *big.Int) string { return leftPad(n.Text(16)) }

func leftPad(hex string) string { return strings.Repeat("0", ABI_WORD_HEX-len(hex)) + hex }
