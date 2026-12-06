package marketdata

import (
	"context"
	"errors"
	"fmt"
	"net/url"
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
	BACKFILL_LIMIT   = 1000
	REFRESH_LIMIT    = 5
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

func (b Binance) Candles(ctx context.Context, asset, tf string, limit int) ([]Candle, error) {
	query := url.Values{"symbol": {asset + USDT_SUFFIX}, "interval": {tf}, "limit": {strconv.Itoa(limit)}}
	var rows [][]any
	if err := getJSON(ctx, b.HTTP, b.SpotURL+"/api/v3/klines?"+query.Encode(), &rows); err != nil {
		return nil, fmt.Errorf("binance klines: %w", err)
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
	field := func(i int) string { s, _ := row[i].(string); return s }
	return Candle{
		TS: time.UnixMilli(int64(openMillis)).UTC(),
		O:  field(KLINE_OPEN), H: field(KLINE_HIGH), L: field(KLINE_LOW), C: field(KLINE_CLOSE), V: field(KLINE_VOLUME),
	}, nil
}

func backfillCandles(ctx context.Context, pool *pgxpool.Pool, binance Binance, assets []string, limit int) error {
	for _, asset := range assets {
		for tf := range timeframes {
			candles, err := binance.Candles(ctx, asset, tf, limit)
			if err != nil {
				return err
			}
			if err := upsertCandles(ctx, pool, asset, tf, candles); err != nil {
				return err
			}
		}
	}
	return nil
}

func upsertCandles(ctx context.Context, pool *pgxpool.Pool, asset, tf string, candles []Candle) error {
	batch := &pgx.Batch{}
	for _, c := range candles {
		batch.Queue(`INSERT INTO market.candles (asset, venue, tf, ts, o, h, l, c, v)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (asset, venue, tf, ts) DO UPDATE SET o = $5, h = $6, l = $7, c = $8, v = $9`,
			asset, VenueBinance, tf, c.TS, c.O, c.H, c.L, c.C, c.V)
	}
	if err := pool.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("upsert candles: %w", err)
	}
	return nil
}

func loadCandles(ctx context.Context, pool *pgxpool.Pool, asset, tf string, from, to time.Time) ([]Candle, error) {
	rows, err := pool.Query(ctx, `SELECT ts, o::text, h::text, l::text, c::text, v::text FROM market.candles
		WHERE asset = $1 AND venue = $2 AND tf = $3 AND ts BETWEEN $4 AND $5 ORDER BY ts LIMIT $6`,
		asset, VenueBinance, tf, from, to, MAX_HISTORY_ROWS)
	if err != nil {
		return nil, fmt.Errorf("load candles: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Candle, error) {
		var c Candle
		err := row.Scan(&c.TS, &c.O, &c.H, &c.L, &c.C, &c.V)
		return c, err
	})
}

func latestClose(ctx context.Context, pool *pgxpool.Pool, asset string) (Candle, error) {
	var c Candle
	err := pool.QueryRow(ctx, `SELECT ts, c::text FROM market.candles WHERE asset = $1
		ORDER BY ts DESC, tf LIMIT 1`, asset).Scan(&c.TS, &c.C)
	return c, err
}
