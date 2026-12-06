package sodax

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"strings"
)

const (
	HEDERA_CHAIN_KEY = "hedera"
	NATIVE_ADDRESS   = "0x0000000000000000000000000000000000000000"
	CONFIG_PATH      = "/v2/be/config/all"
	// Hedera long-zero EVM addresses encode the entity number in the low bytes.
	MAX_ENTITY_NUM_BITS = 64
)

const (
	KindStock  = "stock"
	KindStable = "stable"
	KindNative = "native"
	KindCrypto = "crypto"
)

var stableSymbols = []string{"USDC", "bnUSD", "USDS"}

type Token struct {
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Decimals uint8  `json:"decimals"`
	Address  string `json:"address"`
	ChainKey string `json:"chainKey"`
	IsRWA    bool   `json:"isRwa"`
}

type configResponse struct {
	Config struct {
		Chains map[string]struct {
			SupportedTokens map[string]Token `json:"supportedTokens"`
		} `json:"chains"`
	} `json:"config"`
}

func (c *Client) HederaTokens(ctx context.Context) ([]Token, error) {
	var cfg configResponse
	if err := c.get(ctx, CONFIG_PATH, &cfg); err != nil {
		return nil, err
	}
	chain, ok := cfg.Config.Chains[HEDERA_CHAIN_KEY]
	if !ok {
		return nil, fmt.Errorf("%w: hedera missing from config", ErrUnexpected)
	}
	tokens := make([]Token, 0, len(chain.SupportedTokens))
	for _, tok := range chain.SupportedTokens {
		if tok.ChainKey == HEDERA_CHAIN_KEY {
			tokens = append(tokens, tok)
		}
	}
	return tokens, nil
}

func (t Token) Kind() string {
	switch {
	case t.IsRWA:
		return KindStock
	case strings.EqualFold(t.Address, NATIVE_ADDRESS):
		return KindNative
	case slices.Contains(stableSymbols, t.Symbol):
		return KindStable
	}
	return KindCrypto
}

func (t Token) TokenID() string {
	if t.Kind() == KindNative {
		return ""
	}
	num, ok := new(big.Int).SetString(strings.TrimPrefix(strings.ToLower(t.Address), "0x"), 16)
	if !ok || num.BitLen() > MAX_ENTITY_NUM_BITS {
		return ""
	}
	return "0.0." + num.String()
}
