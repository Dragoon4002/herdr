package marketdata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	candles, err := Binance{SpotURL: srv.URL, HTTP: srv.Client()}.Candles(context.Background(), "HBAR", "1h", 3)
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
	if err := backfillCandles(ctx, pool, binance, []string{"HBAR"}, 3); err != nil {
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

func TestPriceUnknownAsset(t *testing.T) {
	pool, rdb := setupDB(t), redistest.Start(t)
	var body errorBody
	code := getBody(t, newMux(&API{DB: pool, Redis: rdb}), "/price?asset=NOPE", &body)
	if code != http.StatusNotFound || body.Error.Code != "no_price" {
		t.Fatalf("%d %+v", code, body)
	}
}
