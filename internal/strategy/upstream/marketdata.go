package upstream

import (
	"context"
	"net/url"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/eval"
)

type MarketData struct{ client }

func NewMarketData(base string) MarketData { return MarketData{newClient(base)} }

type token struct {
	Symbol string `json:"symbol"`
	Kind   string `json:"kind"`
}

func (m MarketData) tokens(ctx context.Context) ([]token, error) {
	var resp struct {
		Tokens []token `json:"tokens"`
	}
	return resp.Tokens, m.do(ctx, "GET", "/sodax/tokens", nil, &resp)
}

func (m MarketData) Symbols(ctx context.Context) ([]string, error) {
	tokens, err := m.tokens(ctx)
	out := make([]string, len(tokens))
	for i, tok := range tokens {
		out[i] = tok.Symbol
	}
	return out, err
}

func (m MarketData) Kinds(ctx context.Context) (map[string]string, error) {
	tokens, err := m.tokens(ctx)
	out := make(map[string]string, len(tokens))
	for _, tok := range tokens {
		out[tok.Symbol] = tok.Kind
	}
	return out, err
}

type wireCandle struct {
	TS time.Time `json:"ts"`
	O  Decimal   `json:"o"`
	H  Decimal   `json:"h"`
	L  Decimal   `json:"l"`
	C  Decimal   `json:"c"`
	V  Decimal   `json:"v"`
}

func (m MarketData) History(ctx context.Context, asset, timeframe string, from, to time.Time) ([]eval.Candle, error) {
	q := url.Values{"asset": {asset}, "tf": {timeframe}, "from": {from.UTC().Format(time.RFC3339)}, "to": {to.UTC().Format(time.RFC3339)}}
	var resp struct {
		Candles []wireCandle `json:"candles"`
	}
	if err := m.do(ctx, "GET", "/history?"+q.Encode(), nil, &resp); err != nil {
		return nil, err
	}
	out := make([]eval.Candle, len(resp.Candles))
	for i, c := range resp.Candles {
		out[i] = eval.Candle{TS: c.TS, Open: float64(c.O), High: float64(c.H), Low: float64(c.L), Close: float64(c.C), Volume: float64(c.V)}
	}
	return out, nil
}
