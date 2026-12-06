package svc

import (
	"context"
	"encoding/json"
	"net/url"
	"time"
)

type Candle struct {
	TS time.Time `json:"ts"`
	O  string    `json:"o"`
	H  string    `json:"h"`
	L  string    `json:"l"`
	C  string    `json:"c"`
	V  string    `json:"v"`
}

type NewsItem struct {
	ID      string    `json:"id"`
	Source  string    `json:"source"`
	TS      time.Time `json:"ts"`
	Title   string    `json:"title"`
	URL     string    `json:"url"`
	Tickers []string  `json:"tickers"`
}

type Market struct{ client }

func NewMarket(base string) *Market { return &Market{newClient(base)} }

func (m *Market) History(ctx context.Context, asset, tf string, from, to time.Time) ([]Candle, error) {
	q := url.Values{"asset": {asset}, "tf": {tf}}
	setTime(q, "from", from)
	setTime(q, "to", to)
	var out struct {
		Candles []Candle `json:"candles"`
	}
	err := m.get(ctx, "/history", q, &out)
	return out.Candles, err
}

func (m *Market) News(ctx context.Context, asset string, since time.Time) ([]NewsItem, error) {
	q := url.Values{"asset": {asset}}
	setTime(q, "since", since)
	var out struct {
		Items []NewsItem `json:"items"`
	}
	err := m.get(ctx, "/news", q, &out)
	return out.Items, err
}

// Raw proxies read-only endpoints whose payload goes straight to the LLM.
func (m *Market) Raw(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	var out json.RawMessage
	err := m.get(ctx, path, query, &out)
	return out, err
}

func setTime(q url.Values, key string, t time.Time) {
	if !t.IsZero() {
		q.Set(key, t.UTC().Format(time.RFC3339))
	}
}
