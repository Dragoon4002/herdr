package fund

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

const (
	DEFAULT_DEPLOYMENTS = "contracts/deployments/testnet.json"
	ZERO_ADDRESS        = "0x0000000000000000000000000000000000000000"
	CASH_SYMBOL         = "hUSDC"
	TESTNET_CHAIN_ID    = 296
)

type Token struct {
	Symbol   string `json:"symbol"`
	Address  string `json:"address"`
	Decimals uint8  `json:"decimals"`
	Kind     string `json:"kind"`
	Source   string `json:"source"`
}

type Deployments struct {
	ChainID     int64   `json:"chainId"`
	RPC         string  `json:"rpc"`
	Mirror      string  `json:"mirror"`
	HashScan    string  `json:"hashscan"`
	Oracle      string  `json:"oracle"`
	Venue       string  `json:"venue"`
	Factory     string  `json:"factory"`
	Faucet      string  `json:"faucet"`
	PricesTopic string  `json:"pricesTopic"`
	Tokens      []Token `json:"tokens"`
}

// A missing file is not an error: the contracts may not be deployed yet, so callers get the zero-address fixture.
func LoadDeployments(path string) (Deployments, bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Fixture(), false, nil
	}
	if err != nil {
		return Deployments{}, false, fmt.Errorf("fund: read deployments: %w", err)
	}
	var d Deployments
	if err := json.Unmarshal(raw, &d); err != nil {
		return Deployments{}, false, fmt.Errorf("fund: parse deployments: %w", err)
	}
	return d, true, nil
}

func (d Deployments) Token(symbol string) (Token, bool) {
	for _, t := range d.Tokens {
		if t.Symbol == symbol {
			return t, true
		}
	}
	return Token{}, false
}

func (d Deployments) TokenAt(address string) (Token, bool) {
	for _, t := range d.Tokens {
		if strings.EqualFold(t.Address, address) {
			return t, true
		}
	}
	return Token{}, false
}

func (d Deployments) Symbols() []string {
	out := make([]string, len(d.Tokens))
	for i, t := range d.Tokens {
		out[i] = t.Symbol
	}
	return out
}

var fixtureTokens = []Token{
	{CASH_SYMBOL, ZERO_ADDRESS, 6, "stable", ""},
	{"hHBAR", ZERO_ADDRESS, 18, "crypto", "HBAR"},
	{"hBTC", ZERO_ADDRESS, 18, "crypto", "BTC"},
	{"hETH", ZERO_ADDRESS, 18, "crypto", "ETH"},
	{"hSOL", ZERO_ADDRESS, 18, "crypto", "SOL"},
	{"hNVDA", ZERO_ADDRESS, 18, "stock", "xyz:NVDA"},
	{"hAAPL", ZERO_ADDRESS, 18, "stock", "xyz:AAPL"},
	{"hTSLA", ZERO_ADDRESS, 18, "stock", "xyz:TSLA"},
	{"hMSFT", ZERO_ADDRESS, 18, "stock", "xyz:MSFT"},
	{"hGOOGL", ZERO_ADDRESS, 18, "stock", "xyz:GOOGL"},
	{"hAMZN", ZERO_ADDRESS, 18, "stock", "xyz:AMZN"},
	{"hSP500", ZERO_ADDRESS, 18, "index", "xyz:SP500"},
	{"hNDX", ZERO_ADDRESS, 18, "index", "xyz:XYZ100"},
}

func Fixture() Deployments {
	return Deployments{ChainID: TESTNET_CHAIN_ID, RPC: "https://testnet.hashio.io/api",
		Mirror: "https://testnet.mirrornode.hedera.com", HashScan: "https://hashscan.io/testnet",
		Oracle: ZERO_ADDRESS, Venue: ZERO_ADDRESS, Factory: ZERO_ADDRESS, Faucet: ZERO_ADDRESS,
		Tokens: append([]Token(nil), fixtureTokens...)}
}
