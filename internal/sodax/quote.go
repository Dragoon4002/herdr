package sodax

import "context"

const QUOTE_PATH = "/v1/swaps/quote"

type quoteRequest struct {
	TokenSrc         string `json:"tokenSrc"`
	TokenSrcChainKey string `json:"tokenSrcChainKey"`
	TokenDst         string `json:"tokenDst"`
	TokenDstChainKey string `json:"tokenDstChainKey"`
	Amount           string `json:"amount"`
	QuoteType        string `json:"quoteType"`
}

// Amounts are smallest-unit decimal strings; both legs are pinned to Hedera.
func (c *Client) Quote(ctx context.Context, srcAddress, dstAddress, amount string) (string, error) {
	req := quoteRequest{
		TokenSrc: srcAddress, TokenSrcChainKey: HEDERA_CHAIN_KEY,
		TokenDst: dstAddress, TokenDstChainKey: HEDERA_CHAIN_KEY,
		Amount: amount, QuoteType: "exact_input",
	}
	var resp struct {
		QuotedAmount string `json:"quotedAmount"`
	}
	if err := c.post(ctx, QUOTE_PATH, req, &resp); err != nil {
		return "", err
	}
	return resp.QuotedAmount, nil
}
