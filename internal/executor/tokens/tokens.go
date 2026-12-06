package tokens

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

const (
	HBAR           = "HBAR"
	WHBAR          = "WHBAR"
	NATIVE_ADDRESS = "0x0000000000000000000000000000000000000000"
	ENTITY_PREFIX  = "0.0."
)

type Token struct {
	Symbol     string `json:"symbol"`
	TokenID    string `json:"token_id"`
	EVMAddress string `json:"evm_address"`
	Decimals   uint8  `json:"decimals"`
	Kind       string `json:"kind"`
}

const KindStock = "stock"

func (t Token) Native() bool { return t.Symbol == HBAR }

func (r Registry) IsStock(symbol string) bool { return r[symbol].Kind == KindStock }

// StockType derives the action type from token kinds; the caller's declared type is not trusted.
func (r Registry) StockType(a trade.Action) string {
	stock := r.IsStock(a.AssetIn) || r.IsStock(a.AssetOut)
	switch {
	case stock && a.Type == trade.Swap:
		return trade.StockSwap
	case stock && a.Type == trade.LimitPlace:
		return trade.StockLimit
	case !stock && a.Type == trade.StockSwap:
		return trade.Swap
	case !stock && a.Type == trade.StockLimit:
		return trade.LimitPlace
	}
	return a.Type
}

type Registry map[string]Token

// SaucerSwap V2 legs we trade on mainnet; SODAX tokens are merged from the market catalog.
var saucerswap = []Token{
	{Symbol: HBAR, Decimals: 8, EVMAddress: NATIVE_ADDRESS, Kind: "native"},
	{Symbol: WHBAR, TokenID: "0.0.1456986", Decimals: 8, Kind: "crypto"},
	{Symbol: "USDC", TokenID: "0.0.456858", Decimals: 6, Kind: "stable"},
	{Symbol: "SAUCE", TokenID: "0.0.731861", Decimals: 6, Kind: "crypto"},
}

func SaucerSwap() Registry {
	r := Registry{}
	for _, t := range saucerswap {
		if t.EVMAddress == "" {
			t.EVMAddress, _ = EntityAddress(t.TokenID)
		}
		r[t.Symbol] = t
	}
	return r
}

func Load(ctx context.Context, q policy.DBTX) (Registry, error) {
	rows, err := q.Query(ctx, `SELECT symbol, token_id, evm_address, decimals, kind FROM market.sodax_tokens`)
	if err != nil {
		return nil, fmt.Errorf("tokens: load: %w", err)
	}
	catalog, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Token, error) {
		var t Token
		var decimals int16
		err := row.Scan(&t.Symbol, &t.TokenID, &t.EVMAddress, &decimals, &t.Kind)
		t.Decimals = uint8(decimals)
		return t, err
	})
	if err != nil {
		return nil, fmt.Errorf("tokens: load: %w", err)
	}
	return merge(SaucerSwap(), catalog), nil
}

// Hard-coded legs win so a poisoned catalog row can't redirect a known symbol.
func merge(r Registry, catalog []Token) Registry {
	for _, t := range catalog {
		known, ok := r[t.Symbol]
		if !ok {
			r[t.Symbol] = t
			continue
		}
		if conflicts(known, t) {
			slog.Warn("tokens: catalog row conflicts with pinned leg, skipped", "symbol", t.Symbol)
		}
	}
	return r
}

func conflicts(known, row Token) bool {
	return known.Decimals != row.Decimals ||
		!strings.EqualFold(known.EVMAddress, row.EVMAddress) ||
		(row.TokenID != "" && known.TokenID != row.TokenID)
}

// Hedera long-zero addresses carry the entity number in the low 20 bytes.
func EntityAddress(id string) (string, error) {
	num, err := strconv.ParseUint(strings.TrimPrefix(id, ENTITY_PREFIX), 10, 64)
	if err != nil || !strings.HasPrefix(id, ENTITY_PREFIX) {
		return "", fmt.Errorf("tokens: bad entity id %q", id)
	}
	return fmt.Sprintf("0x%040x", num), nil
}
