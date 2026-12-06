package marketdata

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/sodax"
)

const DEFAULT_HISTORY_SPAN = 30 * 24 * time.Hour

var priceVenues = []string{VenueBinance, VenueHyperliquid, VenueSaucerSwap, VenueSodax}

var (
	errUnsupportedPair = errors.New("pair unsupported")
	errBadAmount       = errors.New("amount must be a positive integer in smallest units")
)

type API struct {
	DB          *pgxpool.Pool
	Redis       *redis.Client
	SaucerSwap  *SaucerSwap
	Sodax       SodaxSource
	Events      *EventHub
	HTokens     Deployments
	Testnet     bool
	MaxStreams  int32
	PingEvery   time.Duration
	openStreams atomic.Int32
}

type freshness struct {
	Source string    `json:"source"`
	TS     time.Time `json:"ts"`
	Stale  bool      `json:"stale"`
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (a *API) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /price", a.price)
	mux.HandleFunc("GET /history", a.history)
	mux.HandleFunc("GET /pools", a.pools)
	mux.HandleFunc("GET /quote", a.quote)
	mux.HandleFunc("GET /sodax/tokens", a.sodaxTokens)
	mux.HandleFunc("GET /stocks", a.stocks)
	mux.HandleFunc("GET /pairs", a.pairs)
	mux.HandleFunc("GET /funding", a.funding)
	mux.HandleFunc("GET /news", a.news)
	mux.HandleFunc("GET /stream", a.stream)
	mux.HandleFunc("GET /events/stream", a.eventStream)
	mux.HandleFunc("GET /htokens", a.hTokens)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	var body errorBody
	body.Error.Code, body.Error.Message = code, message
	writeJSON(w, status, body)
}

type priceResponse struct {
	Asset      string `json:"asset"`
	Venue      string `json:"venue"`
	Px         string `json:"px"`
	MarketOpen *bool  `json:"market_open,omitempty"`
	freshness
}

// Only stocks are priced on SODAX, so the venue tells us when the session calendar applies.
func newPriceResponse(asset, venue, px string, fresh freshness) priceResponse {
	res := priceResponse{Asset: asset, Venue: venue, Px: px, freshness: fresh}
	if venue == VenueSodax {
		open := stockMarketOpen(time.Now())
		res.MarketOpen = &open
	}
	return res
}

func (a *API) price(w http.ResponseWriter, r *http.Request) {
	asset, venue := r.URL.Query().Get("asset"), r.URL.Query().Get("venue")
	if asset == "" {
		writeError(w, http.StatusBadRequest, "missing_asset", "asset is required")
		return
	}
	if venue != "" && !slices.Contains(priceVenues, venue) {
		writeError(w, http.StatusBadRequest, "bad_venue", "venue must be one of "+strings.Join(priceVenues, ", "))
		return
	}
	venues := priceVenues
	if venue != "" {
		venues = []string{venue}
	}
	for _, v := range venues {
		if tick, err := redisx.LatestPrice(r.Context(), a.Redis, v, asset); err == nil {
			writeJSON(w, http.StatusOK, newPriceResponse(asset, v, tick.Px, freshness{v, tick.TS.UTC(), false}))
			return
		}
	}
	a.stalePrice(w, r, asset, cmp.Or(venue, a.candleVenue(asset)))
}

// Only candles from the requested venue count: another venue's close is not that venue's price.
func (a *API) stalePrice(w http.ResponseWriter, r *http.Request, asset, venue string) {
	candle, err := latestClose(r.Context(), a.DB, asset, venue)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "no_price", "no live or historical "+venue+" price for "+asset)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, newPriceResponse(asset, venue, candle.C, freshness{venue, candle.TS, true}))
}

type historyResponse struct {
	Asset   string   `json:"asset"`
	TF      string   `json:"tf"`
	Candles []Candle `json:"candles"`
	freshness
}

func (a *API) history(w http.ResponseWriter, r *http.Request) {
	req, err := parseHistoryRequest(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	key := seriesKey{req.asset, a.candleVenue(req.asset), req.tf}
	candles, err := loadCandles(r.Context(), a.DB, key, req.from, req.to, MAX_HISTORY_ROWS)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, historyResponse{req.asset, req.tf, candles, candleFreshness(candles, key)})
}

type historyRequest struct {
	asset, tf string
	from, to  time.Time
}

func parseHistoryRequest(query url.Values) (historyRequest, error) {
	req := historyRequest{asset: query.Get("asset"), tf: cmp.Or(query.Get("tf"), "1h")}
	if _, ok := timeframes[req.tf]; req.asset == "" || !ok {
		return req, errors.New("asset and tf (1m|1h|1d) are required")
	}
	var err error
	req.from, req.to, err = timeRange(query.Get("from"), query.Get("to"))
	return req, err
}

func candleFreshness(candles []Candle, key seriesKey) freshness {
	if len(candles) == 0 {
		return freshness{Source: key.venue, TS: time.Now().UTC(), Stale: true}
	}
	last := candles[len(candles)-1].TS
	// The newest candle opens one step ago; two steps means the feed stopped.
	return freshness{Source: key.venue, TS: last, Stale: time.Since(last) > 2*timeframes[key.tf]}
}

func timeRange(fromRaw, toRaw string) (time.Time, time.Time, error) {
	to, err := parseTimeOr(toRaw, time.Now().UTC())
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	from, err := parseTimeOr(fromRaw, to.Add(-DEFAULT_HISTORY_SPAN))
	return from, to, err
}

func parseTimeOr(raw string, fallback time.Time) (time.Time, error) {
	if raw == "" {
		return fallback, nil
	}
	return time.Parse(time.RFC3339, raw)
}

type poolsResponse struct {
	Pools []Pool `json:"pools"`
	freshness
}

func (a *API) pools(w http.ResponseWriter, r *http.Request) {
	base, quote, ok := strings.Cut(r.URL.Query().Get("pair"), "-")
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_pair", "pair must look like HBAR-USDC")
		return
	}
	pools, err := a.SaucerSwap.PoolsFor(r.Context(), base, quote)
	if err != nil {
		writeError(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, poolsResponse{pools, freshness{Source: VenueSaucerSwap, TS: time.Now().UTC()}})
}

type quoteFunc func(ctx context.Context, in, out, amount string) (Quote, error)

func (a *API) quote(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	in, out, amount := query.Get("in"), query.Get("out"), query.Get("amount")
	if in == "" || out == "" || amount == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "in, out and amount are required")
		return
	}
	quoters := map[string]quoteFunc{VenueSaucerSwap: a.saucerSwapQuote, VenueSodax: a.sodaxQuote}
	quoteFor, ok := quoters[query.Get("venue")]
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_venue", "venue must be saucerswap or sodax")
		return
	}
	quote, err := quoteFor(r.Context(), in, out, amount)
	if err != nil {
		writeQuoteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, quote)
}

// Method value a.SaucerSwap.Quote would panic at map build when SaucerSwap is nil.
func (a *API) saucerSwapQuote(ctx context.Context, in, out, amount string) (Quote, error) {
	return a.SaucerSwap.Quote(ctx, in, out, amount)
}

func writeQuoteError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errBadAmount):
		writeError(w, http.StatusBadRequest, "bad_amount", err.Error())
	case errors.Is(err, errUnsupportedPair):
		writeError(w, http.StatusUnprocessableEntity, "pair_unsupported", err.Error())
	case errors.Is(err, sodax.ErrNoPath):
		writeError(w, http.StatusUnprocessableEntity, "no_path", err.Error())
	case errors.Is(err, sodax.ErrBadRequest):
		writeError(w, http.StatusUnprocessableEntity, "quote_rejected", err.Error())
	case errors.Is(err, sodax.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, "rate_limited", err.Error())
	default:
		writeError(w, http.StatusBadGateway, "quote_unavailable", err.Error())
	}
}
