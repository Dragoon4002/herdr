package marketdata

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"
	_ "time/tzdata"

	"github.com/snehendu098/herdr/internal/sodax"
)

const (
	HOURS_PER_DAY = 24
	// SODAX stock tokens mint/burn Mon 02:00 to Sat 02:00 Central European time, DST included.
	MARKET_OPEN_HOUR  = 2
	MARKET_CLOSE_HOUR = 5*HOURS_PER_DAY + MARKET_OPEN_HOUR
	MARKET_TIMEZONE   = "Europe/Berlin"
)

var (
	marketZone = mustLoadLocation(MARKET_TIMEZONE)
	tokenKinds = []string{sodax.KindStock, sodax.KindStable, sodax.KindNative, sodax.KindCrypto}
)

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func stockMarketOpen(now time.Time) bool {
	t := now.In(marketZone)
	daysSinceMonday := (int(t.Weekday()) + 6) % 7
	hourOfWeek := daysSinceMonday*HOURS_PER_DAY + t.Hour()
	return hourOfWeek >= MARKET_OPEN_HOUR && hourOfWeek < MARKET_CLOSE_HOUR
}

type tokensResponse struct {
	Tokens     []TokenRow `json:"tokens"`
	MarketOpen *bool      `json:"market_open,omitempty"`
	freshness
}

func (a *API) sodaxTokens(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if a.Testnet {
		a.writeHTokenRows(w, kind)
		return
	}
	if kind != "" && !slices.Contains(tokenKinds, kind) {
		writeError(w, http.StatusBadRequest, "bad_kind", "kind must be stock|stable|native|crypto")
		return
	}
	a.writeTokens(w, r, kind)
}

func (a *API) stocks(w http.ResponseWriter, r *http.Request) {
	if a.Testnet {
		a.writeHTokenRows(w, sodax.KindStock)
		return
	}
	a.writeTokens(w, r, sodax.KindStock)
}

func (a *API) writeTokens(w http.ResponseWriter, r *http.Request, kind string) {
	tokens, err := listTokens(r.Context(), a.DB, kind)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	now := time.Now().UTC()
	body := tokensResponse{Tokens: tokens, freshness: freshness{VenueSodax, now, len(tokens) == 0}}
	if kind == sodax.KindStock {
		open := stockMarketOpen(now)
		body.MarketOpen = &open
	}
	writeJSON(w, http.StatusOK, body)
}

type pairsResponse struct {
	Pairs []PairRow `json:"pairs"`
	freshness
}

func (a *API) pairs(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("venue") != VenueSodax {
		writeError(w, http.StatusBadRequest, "bad_venue", "only venue=sodax has a pair catalog")
		return
	}
	pairs, err := listPairs(r.Context(), a.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pairsResponse{pairs, catalogFreshness(pairs)})
}

// A catalog older than two refresh cycles means the refresher is down.
func catalogFreshness(pairs []PairRow) freshness {
	var newest time.Time
	for _, p := range pairs {
		if p.LastQuoteAt.After(newest) {
			newest = p.LastQuoteAt
		}
	}
	return freshness{VenueSodax, newest, time.Since(newest) > 2*CATALOG_REFRESH}
}

func (a *API) sodaxQuote(ctx context.Context, in, out, amount string) (Quote, error) {
	if _, err := parseAmount(amount); err != nil {
		return Quote{}, err
	}
	src, err := findToken(ctx, a.DB, in)
	if err != nil {
		return Quote{}, err
	}
	dst, err := findToken(ctx, a.DB, out)
	if err != nil {
		return Quote{}, err
	}
	if err := a.requireListedPair(ctx, in, out); err != nil {
		return Quote{}, err
	}
	quoted, err := a.Sodax.Quote(ctx, src.EVMAddress, dst.EVMAddress, amount)
	if err != nil {
		return Quote{}, err
	}
	return Quote{VenueSodax, in, out, amount, quoted, dst.Decimals, freshness{VenueSodax, time.Now().UTC(), false}}, nil
}

// Only pairs whose last probe succeeded are quotable; a known no_path is answered without calling SODAX.
func (a *API) requireListedPair(ctx context.Context, in, out string) error {
	status, err := pairStatus(ctx, a.DB, in, out)
	switch {
	case err != nil:
		return err
	case status == StatusOK:
		return nil
	case status == StatusNoPath:
		return fmt.Errorf("%w: %s->%s", sodax.ErrNoPath, in, out)
	case status == "":
		return fmt.Errorf("%w: %s->%s is not a hub pair (route via USDC or HBAR)", errUnsupportedPair, in, out)
	}
	return fmt.Errorf("%w: %s->%s last probe failed", errUnsupportedPair, in, out)
}
