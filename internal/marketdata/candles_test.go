package marketdata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/redisx/redistest"
)

func setupDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool, err := db.Connect(ctx, dbtest.StartPostgres(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

// Forces a non-UTC local zone so any timestamp not converted at the scan boundary shows up.
func TestMain(m *testing.M) {
	time.Local = time.FixedZone("IST", 5*3600+1800)
	os.Exit(m.Run())
}

func isUTC(ts time.Time) bool {
	_, offset := ts.Zone()
	return offset == 0
}

func newMux(api *API) *http.ServeMux {
	mux := http.NewServeMux()
	api.Routes(mux)
	return mux
}

func getBody(t *testing.T, handler http.Handler, target string, out any) int {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
		t.Fatalf("%s: decode %q: %v", target, rec.Body.String(), err)
	}
	return rec.Code
}

func TestBinanceCandles(t *testing.T) {
	srv := fixtureServer(t, map[string]string{"GET /api/v3/klines": "binance_klines.json"})
	candles, err := Binance{SpotURL: srv.URL, HTTP: srv.Client()}.Candles(context.Background(), "HBAR", "1h", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(candles) != 3 || candles[0].O == "" || candles[0].TS.IsZero() || !candles[0].TS.Before(candles[1].TS) {
		t.Fatalf("candles %+v", candles)
	}
}

func TestHistoryAndPriceEndpoints(t *testing.T) {
	pool, rdb := setupDB(t), redistest.Start(t)
	ctx := context.Background()
	srv := fixtureServer(t, map[string]string{"GET /api/v3/klines": "binance_klines.json"})
	binance := Binance{SpotURL: srv.URL, HTTP: srv.Client()}
	if err := syncCandles(ctx, pool, binance, []string{"HBAR"}); err != nil {
		t.Fatal(err)
	}
	mux := newMux(&API{DB: pool, Redis: rdb})

	var history historyResponse
	code := getBody(t, mux, "/history?asset=HBAR&tf=1h&from=2020-01-01T00:00:00Z", &history)
	if code != http.StatusOK || len(history.Candles) != 3 || history.Source != VenueBinance {
		t.Fatalf("history %d %+v", code, history)
	}

	var price priceResponse
	getBody(t, mux, "/price?asset=HBAR", &price)
	if !price.Stale || price.Px != history.Candles[2].C {
		t.Fatalf("candle fallback %+v", price)
	}
	tick := redisx.Tick{Asset: "HBAR", Venue: VenueHyperliquid, Px: "0.05", TS: time.Now().UTC()}
	if err := redisx.PublishTick(ctx, rdb, tick); err != nil {
		t.Fatal(err)
	}
	getBody(t, mux, "/price?asset=HBAR", &price)
	if price.Stale || price.Px != "0.05" || price.Venue != VenueHyperliquid {
		t.Fatalf("live price %+v", price)
	}
}

func TestParseKlineRejectsNonStringFields(t *testing.T) {
	row := []any{float64(1796533200000), "1", 2.0, "0.5", "1", "10"}
	if _, err := parseKline(row); err == nil {
		t.Fatal("want error for numeric high")
	}
}

func seedCandles(t *testing.T, pool *pgxpool.Pool, start time.Time, n int) {
	t.Helper()
	var candles []Candle
	for i := range n {
		candles = append(candles, Candle{TS: start.Add(time.Duration(i) * time.Hour), O: "1", H: "1", L: "1", C: strconv.Itoa(i), V: "1"})
	}
	if err := upsertCandles(context.Background(), pool, seriesKey{"HBAR", VenueBinance, "1h"}, candles); err != nil {
		t.Fatal(err)
	}
}

func TestLoadCandlesKeepsNewestWithinLimit(t *testing.T) {
	pool := setupDB(t)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seedCandles(t, pool, start, 5)
	candles, err := loadCandles(context.Background(), pool, seriesKey{"HBAR", VenueBinance, "1h"}, start, start.Add(24*time.Hour), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(candles) != 3 || candles[0].C != "2" || candles[2].C != "4" || candles[0].TS.Location() != time.UTC {
		t.Fatalf("candles %+v", candles)
	}
}

type klineRecorder struct {
	mu         sync.Mutex
	startTimes map[string]string
}

func (k *klineRecorder) serve(t *testing.T) Binance {
	body := fixture(t, "binance_klines.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("symbol") == "BADUSDT" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		k.mu.Lock()
		k.startTimes[query.Get("interval")] = query.Get("startTime")
		k.mu.Unlock()
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return Binance{SpotURL: srv.URL, HTTP: srv.Client()}
}

func TestSyncCandlesResumesFromLastStoredAndSkipsBadAssets(t *testing.T) {
	pool := setupDB(t)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seedCandles(t, pool, start, 2)
	recorder := &klineRecorder{startTimes: map[string]string{}}
	err := syncCandles(context.Background(), pool, recorder.serve(t), []string{"BAD", "HBAR"})
	if err == nil {
		t.Fatal("want BAD asset error")
	}
	lastStored := strconv.FormatInt(start.Add(time.Hour).UnixMilli(), 10)
	if recorder.startTimes["1h"] != lastStored || recorder.startTimes["1d"] != "" {
		t.Fatalf("startTimes %v want 1h=%s", recorder.startTimes, lastStored)
	}
	var stored int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM market.candles WHERE tf = '1d'`).Scan(&stored)
	if stored == 0 {
		t.Fatal("HBAR not synced after BAD failed")
	}
}

func TestPriceVenueRules(t *testing.T) {
	pool, rdb := setupDB(t), redistest.Start(t)
	seedCandles(t, pool, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 1)
	mux := newMux(&API{DB: pool, Redis: rdb})
	var body errorBody
	if code := getBody(t, mux, "/price?asset=HBAR&venue=kraken", &body); code != http.StatusBadRequest || body.Error.Code != "bad_venue" {
		t.Fatalf("unknown venue %d %+v", code, body)
	}
	if code := getBody(t, mux, "/price?asset=HBAR&venue=hyperliquid", &body); code != http.StatusNotFound {
		t.Fatalf("hyperliquid without tick must not fall back to binance: %d", code)
	}
	var price priceResponse
	if code := getBody(t, mux, "/price?asset=HBAR&venue=binance", &price); code != http.StatusOK || !price.Stale || price.Venue != VenueBinance {
		t.Fatalf("binance stale %d %+v", code, price)
	}
}

func TestStockPriceCarriesMarketHours(t *testing.T) {
	pool, rdb := setupDB(t), redistest.Start(t)
	tick := redisx.Tick{Asset: "NVDA", Venue: VenueSodax, Px: "180", TS: time.Now().UTC(), Src: SRC_REST}
	if err := redisx.PublishTick(context.Background(), rdb, tick); err != nil {
		t.Fatal(err)
	}
	mux := newMux(&API{DB: pool, Redis: rdb})
	var stock priceResponse
	if code := getBody(t, mux, "/price?asset=NVDA", &stock); code != http.StatusOK || stock.MarketOpen == nil || *stock.MarketOpen != stockMarketOpen(time.Now()) {
		t.Fatalf("stock %d %+v", code, stock)
	}
	seedCandles(t, pool, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 1)
	var crypto priceResponse
	if getBody(t, mux, "/price?asset=HBAR", &crypto); crypto.MarketOpen != nil {
		t.Fatalf("crypto has market hours: %+v", crypto)
	}
}

func TestPriceUnknownAsset(t *testing.T) {
	pool, rdb := setupDB(t), redistest.Start(t)
	var body errorBody
	code := getBody(t, newMux(&API{DB: pool, Redis: rdb}), "/price?asset=NOPE", &body)
	if code != http.StatusNotFound || body.Error.Code != "no_price" {
		t.Fatalf("%d %+v", code, body)
	}
}
