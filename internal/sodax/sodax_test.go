package sodax

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
)

func fixtureServer(t *testing.T, quote http.HandlerFunc) *Client {
	t.Helper()
	config, err := os.ReadFile("testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/be/config/all", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(config) })
	if quote != nil {
		mux.HandleFunc("POST /v1/swaps/quote", quote)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, APIKey: "test-key", HTTP: srv.Client()}
}

func TestHederaTokensOnly(t *testing.T) {
	client := fixtureServer(t, nil)
	tokens, err := client.HederaTokens(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var symbols []string
	for _, tok := range tokens {
		if tok.ChainKey != HEDERA_CHAIN_KEY {
			t.Errorf("non-hedera token leaked: %+v", tok)
		}
		symbols = append(symbols, tok.Symbol)
	}
	slices.Sort(symbols)
	want := []string{"AAPL", "ETH", "HBAR", "NVDA", "USDC", "bnUSD"}
	if !slices.Equal(symbols, want) {
		t.Fatalf("symbols %v want %v", symbols, want)
	}
}

func TestTokenKindAndID(t *testing.T) {
	client := fixtureServer(t, nil)
	tokens, _ := client.HederaTokens(context.Background())
	bySymbol := map[string]Token{}
	for _, tok := range tokens {
		bySymbol[tok.Symbol] = tok
	}
	cases := []struct{ symbol, kind, tokenID string }{
		{"NVDA", KindStock, "0.0.10839711"},
		{"USDC", KindStable, "0.0.456858"},
		{"bnUSD", KindStable, "0.0.10496106"},
		{"HBAR", KindNative, ""},
		{"ETH", KindCrypto, "0.0.10807290"},
	}
	for _, c := range cases {
		tok := bySymbol[c.symbol]
		if tok.Kind() != c.kind || tok.TokenID() != c.tokenID {
			t.Errorf("%s: kind %q id %q, want %q %q", c.symbol, tok.Kind(), tok.TokenID(), c.kind, c.tokenID)
		}
	}
}

func TestQuoteSendsKeyAndHederaChains(t *testing.T) {
	var got map[string]string
	client := fixtureServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"quotedAmount":"498123456"}`))
	})
	out, err := client.Quote(context.Background(), "0xsrc", "0xdst", "1000000")
	if err != nil || out != "498123456" {
		t.Fatalf("Quote = %q, %v", out, err)
	}
	if got["tokenSrcChainKey"] != HEDERA_CHAIN_KEY || got["tokenDstChainKey"] != HEDERA_CHAIN_KEY || got["quoteType"] != "exact_input" {
		t.Fatalf("request %v", got)
	}
}

func TestQuoteErrors(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   error
	}{
		{http.StatusBadGateway, `{"message":"No path found for swap"}`, ErrNoPath},
		{http.StatusBadGateway, `{"message":"solver timeout"}`, ErrSolver},
		{http.StatusTooManyRequests, ``, ErrRateLimited},
		{http.StatusBadRequest, `{"message":"amount must be positive"}`, ErrBadRequest},
		{http.StatusUnprocessableEntity, `{"message":"getQuote failed: No path was found between 0xa and 0xb"}`, ErrNoPath},
		{http.StatusUnprocessableEntity, `{"message":"getQuote failed: Input amount too low","code":-23}`, ErrBadRequest},
	}
	for _, c := range cases {
		client := fixtureServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		})
		_, err := client.Quote(context.Background(), "0xsrc", "0xdst", "1")
		if !errors.Is(err, c.want) {
			t.Errorf("status %d body %q: err %v, want %v", c.status, c.body, err, c.want)
		}
	}
}
