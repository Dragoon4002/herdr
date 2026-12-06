package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/snehendu098/herdr/internal/redisx"
)

const (
	NetworkTestnet      = "testnet"
	DEFAULT_DEPLOYMENTS = "contracts/deployments/testnet.json"
	HUSDC               = "hUSDC"
	HUSDC_PX            = "1"
	XYZ_DEX             = "xyz"
	XYZ_PREFIX          = XYZ_DEX + ":"
	ZERO_ADDRESS        = "0x0000000000000000000000000000000000000000"
)

type HToken struct {
	Symbol   string `json:"symbol"`
	Address  string `json:"address"`
	Decimals uint8  `json:"decimals"`
	Kind     string `json:"kind"`
	Source   string `json:"source"`
}

type Deployments struct {
	ChainID     int64    `json:"chainId"`
	RPC         string   `json:"rpc"`
	Oracle      string   `json:"oracle"`
	Venue       string   `json:"venue"`
	PricesTopic string   `json:"pricesTopic"`
	Tokens      []HToken `json:"tokens"`
}

// The deploy script may not have run yet; the universe is known, only addresses are missing.
var defaultHTokens = []HToken{
	{"hUSDC", ZERO_ADDRESS, 6, "stable", ""},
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

func LoadDeployments(path string) (Deployments, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Deployments{Tokens: defaultHTokens}, nil
	}
	if err != nil {
		return Deployments{}, fmt.Errorf("deployments: %w", err)
	}
	var d Deployments
	if err := json.Unmarshal(raw, &d); err != nil {
		return Deployments{}, fmt.Errorf("deployments %s: %w", path, err)
	}
	d.Tokens = completeTokens(d.Tokens)
	return d, nil
}

func completeTokens(tokens []HToken) []HToken {
	if len(tokens) == 0 {
		return defaultHTokens
	}
	for i := range tokens {
		if tokens[i].Address == "" {
			tokens[i].Address = ZERO_ADDRESS
		}
		if tokens[i].Source == "" {
			tokens[i].Source = defaultSource(tokens[i].Symbol)
		}
	}
	return tokens
}

func defaultSource(symbol string) string {
	tok, _ := findHToken(defaultHTokens, symbol)
	return tok.Source
}

func HasAddress(address string) bool {
	return address != "" && !strings.EqualFold(address, ZERO_ADDRESS)
}

func (d Deployments) Symbols() []string {
	symbols := make([]string, len(d.Tokens))
	for i, tok := range d.Tokens {
		symbols[i] = tok.Symbol
	}
	return symbols
}

func (d Deployments) Token(symbol string) (HToken, bool) { return findHToken(d.Tokens, symbol) }

func findHToken(tokens []HToken, symbol string) (HToken, bool) {
	for _, tok := range tokens {
		if tok.Symbol == symbol {
			return tok, true
		}
	}
	return HToken{}, false
}

// HTokenFeed prices every h-token from Hyperliquid: crypto from allMids, stocks and indices from the xyz dex mark.
type HTokenFeed struct {
	Hyperliquid Hyperliquid
	Tokens      []HToken
	Live        func() bool
}

func (h HTokenFeed) Ticks(ctx context.Context, _ []string) ([]redisx.Tick, error) {
	// While the WebSocket streams, REST would only spend rate limit on older prices; hUSDC still needs its fixed tick.
	if h.Live != nil && h.Live() {
		return hTokenTicks(h.Tokens, nil, time.Now().UTC()), nil
	}
	quotes, err := h.Hyperliquid.quotes(ctx)
	if err != nil {
		return nil, fmt.Errorf("hyperliquid htokens: %w", err)
	}
	return hTokenTicks(h.Tokens, quotes, time.Now().UTC()), nil
}

func hTokenTicks(tokens []HToken, quotes map[string]string, now time.Time) []redisx.Tick {
	ticks := make([]redisx.Tick, 0, len(tokens))
	for _, tok := range tokens {
		px, ok := quotes[tok.Source]
		if tok.Symbol == HUSDC {
			px, ok = HUSDC_PX, true
		}
		if ok {
			ticks = append(ticks, redisx.Tick{Asset: tok.Symbol, Venue: VenueHyperliquid, Px: px, TS: now, Src: SRC_REST})
		}
	}
	return ticks
}

// One map keyed by Hyperliquid coin name: "BTC" from allMids, "xyz:NVDA" from the xyz dex.
func (h Hyperliquid) quotes(ctx context.Context) (map[string]string, error) {
	quotes := map[string]string{}
	if err := postJSON(ctx, h.HTTP, h.URL+"/info", map[string]string{"type": "allMids"}, &quotes); err != nil {
		return nil, err
	}
	names, contexts, err := h.assetContexts(ctx, XYZ_DEX)
	if err != nil {
		return nil, err
	}
	for i, name := range names {
		if contexts[i].MarkPx != "" {
			quotes[name] = contexts[i].MarkPx
		}
	}
	return quotes, nil
}

func (HTokenFeed) Venue() string { return VenueHyperliquid }

// CloseTime is decoded only so the "T" key cannot case-fold onto OpenTime.
type hyperliquidCandle struct {
	OpenTime  int64  `json:"t"`
	CloseTime int64  `json:"T"`
	O         string `json:"o"`
	H         string `json:"h"`
	L         string `json:"l"`
	C         string `json:"c"`
	V         string `json:"v"`
}

// hUSDC and unknown symbols have no market, so they simply have no candles.
func (h HTokenFeed) Candles(ctx context.Context, asset, tf string, since time.Time) ([]Candle, error) {
	tok, _ := findHToken(h.Tokens, asset)
	if tok.Source == "" {
		return nil, nil
	}
	if since.IsZero() {
		since = time.Now().Add(-KLINE_PAGE_LIMIT * timeframes[tf])
	}
	req := map[string]any{"coin": tok.Source, "interval": tf, "startTime": since.UnixMilli()}
	var rows []hyperliquidCandle
	if err := postJSON(ctx, h.Hyperliquid.HTTP, h.Hyperliquid.URL+"/info", map[string]any{"type": "candleSnapshot", "req": req}, &rows); err != nil {
		return nil, fmt.Errorf("hyperliquid candles %s %s: %w", asset, tf, err)
	}
	candles := make([]Candle, len(rows))
	for i, r := range rows {
		candles[i] = Candle{TS: time.UnixMilli(r.OpenTime).UTC(), O: r.O, H: r.H, L: r.L, C: r.C, V: r.V}
	}
	return candles, nil
}
