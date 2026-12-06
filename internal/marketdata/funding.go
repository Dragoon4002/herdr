package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/snehendu098/herdr/internal/redisx"
)

const (
	FUNDING_INTERVAL  = time.Minute
	STALE_FUNDING_AGE = 5 * FUNDING_INTERVAL
	// Rates are normalised to Binance's 8h period; Hyperliquid pays hourly.
	HYPERLIQUID_PERIODS_PER_8H = 8
)

type Funding struct {
	Symbol string    `json:"-"`
	Venue  string    `json:"venue"`
	Rate   string    `json:"rate"`
	OI     string    `json:"oi"`
	Mark   string    `json:"mark"`
	Index  string    `json:"index"`
	TS     time.Time `json:"ts"`
	Stale  bool      `json:"stale" db:"-"`
}

type FundingSource interface {
	Funding(ctx context.Context, symbols []string) ([]Funding, error)
}

func (b Binance) Funding(ctx context.Context, symbols []string) ([]Funding, error) {
	rows := make([]Funding, 0, len(symbols))
	for _, symbol := range symbols {
		row, err := b.fundingFor(ctx, symbol)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (b Binance) fundingFor(ctx context.Context, symbol string) (Funding, error) {
	query := "?symbol=" + symbol + USDT_SUFFIX
	var premium struct {
		MarkPrice, IndexPrice, LastFundingRate string
		Time                                   int64
	}
	var oi struct{ OpenInterest string }
	if err := getJSON(ctx, b.HTTP, b.FuturesURL+"/fapi/v1/premiumIndex"+query, &premium); err != nil {
		return Funding{}, fmt.Errorf("binance funding: %w", err)
	}
	if err := getJSON(ctx, b.HTTP, b.FuturesURL+"/fapi/v1/openInterest"+query, &oi); err != nil {
		return Funding{}, fmt.Errorf("binance open interest: %w", err)
	}
	ts := time.UnixMilli(premium.Time).UTC().Truncate(FUNDING_INTERVAL)
	return Funding{symbol, VenueBinance, premium.LastFundingRate, oi.OpenInterest, premium.MarkPrice, premium.IndexPrice, ts, false}, nil
}

type hyperliquidContext struct {
	Funding, OpenInterest, MarkPx, OraclePx string
}

func (h Hyperliquid) Funding(ctx context.Context, symbols []string) ([]Funding, error) {
	names, contexts, err := h.assetContexts(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("hyperliquid funding: %w", err)
	}
	ts := time.Now().UTC().Truncate(FUNDING_INTERVAL)
	var rows []Funding
	for i, name := range names {
		if slices.Contains(symbols, name) {
			c := contexts[i]
			rows = append(rows, Funding{name, VenueHyperliquid, per8h(c.Funding), c.OpenInterest, c.MarkPx, c.OraclePx, ts, false})
		}
	}
	return rows, nil
}

// An empty dex is the main perp universe; builder dexes such as xyz list stocks and indices.
func (h Hyperliquid) assetContexts(ctx context.Context, dex string) ([]string, []hyperliquidContext, error) {
	body := map[string]string{"type": "metaAndAssetCtxs"}
	if dex != "" {
		body["dex"] = dex
	}
	var raw []json.RawMessage
	if err := postJSON(ctx, h.HTTP, h.URL+"/info", body, &raw); err != nil {
		return nil, nil, err
	}
	var meta struct{ Universe []struct{ Name string } }
	var contexts []hyperliquidContext
	if len(raw) != 2 || json.Unmarshal(raw[0], &meta) != nil || json.Unmarshal(raw[1], &contexts) != nil {
		return nil, nil, fmt.Errorf("unexpected metaAndAssetCtxs shape")
	}
	names := make([]string, 0, len(contexts))
	for i := range min(len(meta.Universe), len(contexts)) {
		names = append(names, meta.Universe[i].Name)
	}
	return names, contexts[:len(names)], nil
}

func per8h(hourly string) string {
	if scaled, ok := scaleDecimal(hourly, HYPERLIQUID_PERIODS_PER_8H); ok {
		return scaled
	}
	return hourly
}

func syncFunding(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, source FundingSource, symbols []string) error {
	rows, err := source.Funding(ctx, symbols)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := storeFunding(ctx, pool, row); err != nil {
			return err
		}
		body, _ := json.Marshal(row)
		if err := rdb.Publish(ctx, redisx.FundingChannel(row.Venue, row.Symbol), body).Err(); err != nil {
			return fmt.Errorf("publish funding: %w", err)
		}
	}
	return nil
}

func storeFunding(ctx context.Context, pool *pgxpool.Pool, f Funding) error {
	_, err := pool.Exec(ctx, `INSERT INTO market.funding (symbol, venue, ts, rate, oi, mark, index)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::numeric, NULLIF($6, '')::numeric, NULLIF($7, '')::numeric)
		ON CONFLICT (symbol, venue, ts) DO UPDATE SET rate = $4, oi = EXCLUDED.oi, mark = EXCLUDED.mark, index = EXCLUDED.index`,
		f.Symbol, f.Venue, f.TS, f.Rate, f.OI, f.Mark, f.Index)
	if err != nil {
		return fmt.Errorf("store funding: %w", err)
	}
	return nil
}

func latestFunding(ctx context.Context, pool *pgxpool.Pool, symbol string) ([]Funding, error) {
	rows, err := pool.Query(ctx, `SELECT DISTINCT ON (venue) symbol, venue, rate::text,
			COALESCE(oi::text, ''), COALESCE(mark::text, ''), COALESCE(index::text, ''), ts
		FROM market.funding WHERE symbol = $1 ORDER BY venue, ts DESC`, symbol)
	if err != nil {
		return nil, fmt.Errorf("latest funding: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Funding])
}

type fundingResponse struct {
	Rows []Funding `json:"rows"`
	freshness
}

func (a *API) funding(w http.ResponseWriter, r *http.Request) {
	symbol := r.URL.Query().Get("symbol")
	if symbol == "" {
		writeError(w, http.StatusBadRequest, "missing_symbol", "symbol is required")
		return
	}
	rows, err := latestFunding(r.Context(), a.DB, symbol)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, fundingResponse{rows, markFundingStaleness(rows)})
}

// Each venue goes stale on its own; the envelope is stale only when no venue is fresh.
func markFundingStaleness(rows []Funding) freshness {
	var newest time.Time
	venues := make([]string, 0, len(rows))
	for i := range rows {
		rows[i].TS = rows[i].TS.UTC()
		rows[i].Stale = time.Since(rows[i].TS) > STALE_FUNDING_AGE
		venues = append(venues, rows[i].Venue)
		if rows[i].TS.After(newest) {
			newest = rows[i].TS
		}
	}
	return freshness{strings.Join(venues, ","), newest, time.Since(newest) > STALE_FUNDING_AGE}
}
