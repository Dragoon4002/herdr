package marketdata

import (
	"net/http"
	"time"

	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/sodax"
)

const KIND_INDEX = "index"

type hTokenRow struct {
	HToken
	Price string `json:"price"`
	Stale bool   `json:"stale"`
}

func (a *API) hTokens(w http.ResponseWriter, r *http.Request) {
	rows := make([]hTokenRow, 0, len(a.HTokens.Tokens))
	for _, tok := range a.HTokens.Tokens {
		row := hTokenRow{HToken: tok, Stale: true}
		if tick, err := redisx.LatestPrice(r.Context(), a.Redis, VenueHyperliquid, tok.Symbol); err == nil {
			row.Price, row.Stale = tick.Px, false
		}
		rows = append(rows, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": rows, "source": VenueHyperliquid, "ts": time.Now().UTC()})
}

// Testnet stocks trade on our own venue around the clock, so the market is always open.
func (a *API) writeHTokenRows(w http.ResponseWriter, kind string) {
	tokens := make([]TokenRow, 0, len(a.HTokens.Tokens))
	for _, tok := range a.HTokens.Tokens {
		if matchesKind(tok.Kind, kind) {
			tokens = append(tokens, TokenRow{tok.Symbol, tok.Symbol, tok.Kind, "", tok.Address, tok.Decimals, []string{HUSDC}})
		}
	}
	open := true
	body := tokensResponse{Tokens: tokens, MarketOpen: &open, freshness: freshness{VenueHyperliquid, time.Now().UTC(), false}}
	writeJSON(w, http.StatusOK, body)
}

// Indices trade like stocks on the testnet venue, so the stock list includes them.
func matchesKind(tokenKind, want string) bool {
	return want == "" || tokenKind == want || (want == sodax.KindStock && tokenKind == KIND_INDEX)
}

func (a *API) candleVenue(asset string) string {
	if _, ok := a.HTokens.Token(asset); ok {
		return VenueHyperliquid
	}
	return VenueBinance
}
