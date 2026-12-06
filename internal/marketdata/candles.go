package marketdata

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	KLINE_OPEN_TIME = iota
	KLINE_OPEN
	KLINE_HIGH
	KLINE_LOW
	KLINE_CLOSE
	KLINE_VOLUME
	KLINE_MIN_FIELDS
)

const (
	KLINE_PAGE_LIMIT = 1000
	MAX_HISTORY_ROWS = 5000
)

var (
	timeframes  = map[string]time.Duration{"1m": time.Minute, "1h": time.Hour, "1d": 24 * time.Hour}
	errBadKline = errors.New("binance: malformed kline")
)

type Candle struct {
	TS time.Time `json:"ts"`
	O  string    `json:"o"`
	H  string    `json:"h"`
	L  string    `json:"l"`
	C  string    `json:"c"`
	V  string    `json:"v"`
}

// A zero since fetches the latest page; otherwise resume from the last stored candle so outages backfill.
func (b Binance) Candles(ctx context.Context, asset, tf string, since time.Time) ([]Candle, error) {
	query := url.Values{"symbol": {asset + USDT_SUFFIX}, "interval": {tf}, "limit": {strconv.Itoa(KLINE_PAGE_LIMIT)}}
	if !since.IsZero() {
		query.Set("startTime", strconv.FormatInt(since.UnixMilli(), 10))
	}
	var rows [][]any
	if err := getJSON(ctx, b.HTTP, b.SpotURL+"/api/v3/klines?"+query.Encode(), &rows); err != nil {
		return nil, fmt.Errorf("binance klines %s %s: %w", asset, tf, err)
	}
	candles := make([]Candle, 0, len(rows))
	for _, row := range rows {
		candle, err := parseKline(row)
		if err != nil {
			return nil, err
		}
		candles = append(candles, candle)
	}
	return candles, nil
}

func parseKline(row []any) (Candle, error) {
	if len(row) < KLINE_MIN_FIELDS {
		return Candle{}, errBadKline
	}
	openMillis, ok := row[KLINE_OPEN_TIME].(float64)
	if !ok {
		return Candle{}, errBadKline
	}
	values := make([]string, 0, KLINE_MIN_FIELDS-KLINE_OPEN)
	for _, field := range row[KLINE_OPEN:KLINE_MIN_FIELDS] {
		value, ok := field.(string)
		if !ok {
			return Candle{}, errBadKline
		}
		values = append(values, value)
	}
	ts := time.UnixMilli(int64(openMillis)).UTC()
	return Candle{TS: ts, O: values[0], H: values[1], L: values[2], C: values[3], V: values[4]}, nil
}

type CandleSource interface {
	Venue() string
	Candles(ctx context.Context, asset, tf string, since time.Time) ([]Candle, error)
}

func (Binance) Venue() string { return VenueBinance }

func syncCandles(ctx context.Context, pool *pgxpool.Pool, source CandleSource, assets []string) error {
	var errs []error
	for _, asset := range assets {
		for tf := range timeframes {
			errs = append(errs, syncSeries(ctx, pool, source, asset, tf))
		}
	}
	return errors.Join(errs...)
}

func syncSeries(ctx context.Context, pool *pgxpool.Pool, source CandleSource, asset, tf string) error {
	key := seriesKey{asset, source.Venue(), tf}
	since, err := lastCandleTS(ctx, pool, key)
	if err != nil {
		return err
	}
	candles, err := source.Candles(ctx, asset, tf, since)
	if err != nil {
		return err
	}
	return upsertCandles(ctx, pool, key, candles)
}

type seriesKey struct{ asset, venue, tf string }

func lastCandleTS(ctx context.Context, pool *pgxpool.Pool, key seriesKey) (time.Time, error) {
	var last *time.Time
	err := pool.QueryRow(ctx, `SELECT max(ts) FROM market.candles WHERE asset = $1 AND venue = $2 AND tf = $3`,
		key.asset, key.venue, key.tf).Scan(&last)
	if err != nil || last == nil {
		return time.Time{}, err
	}
	return last.UTC(), nil
}

func upsertCandles(ctx context.Context, pool *pgxpool.Pool, key seriesKey, candles []Candle) error {
	batch := &pgx.Batch{}
	for _, c := range candles {
		batch.Queue(`INSERT INTO market.candles (asset, venue, tf, ts, o, h, l, c, v)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (asset, venue, tf, ts) DO UPDATE SET o = $5, h = $6, l = $7, c = $8, v = $9`,
			key.asset, key.venue, key.tf, c.TS, c.O, c.H, c.L, c.C, c.V)
	}
	if err := pool.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("upsert candles: %w", err)
	}
	return nil
}

// Newest rows win when the range exceeds the limit; callers get them oldest-first.
func loadCandles(ctx context.Context, pool *pgxpool.Pool, key seriesKey, from, to time.Time, limit int) ([]Candle, error) {
	rows, err := pool.Query(ctx, `SELECT ts, o::text, h::text, l::text, c::text, v::text FROM market.candles
		WHERE asset = $1 AND venue = $2 AND tf = $3 AND ts BETWEEN $4 AND $5 ORDER BY ts DESC LIMIT $6`,
		key.asset, key.venue, key.tf, from, to, limit)
	if err != nil {
		return nil, fmt.Errorf("load candles: %w", err)
	}
	candles, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Candle, error) {
		var c Candle
		err := row.Scan(&c.TS, &c.O, &c.H, &c.L, &c.C, &c.V)
		c.TS = c.TS.UTC()
		return c, err
	})
	slices.Reverse(candles)
	return candles, err
}

func latestClose(ctx context.Context, pool *pgxpool.Pool, asset, venue string) (Candle, error) {
	var c Candle
	err := pool.QueryRow(ctx, `SELECT ts, c::text FROM market.candles WHERE asset = $1 AND venue = $2
		ORDER BY ts DESC, tf LIMIT 1`, asset, venue).Scan(&c.TS, &c.C)
	c.TS = c.TS.UTC()
	return c, err
}
