package backtest

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/strategy/eval"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

func testPool(t *testing.T) *pgxpool.Pool {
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

func waitDone(t *testing.T, svc *Service, id int64) Record {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		rec, err := svc.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if rec.Status != StatusRunning {
			return rec
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("backtest never finished")
	return Record{}
}

func TestServicePersistsReportAndTrades(t *testing.T) {
	pool := testPool(t)
	svc := NewService(context.Background(), pool, Engine{History: &fakeHistory{candles: rampCandles(40)}, InitialEquity: 1000})
	id, err := svc.Start(context.Background(), Strategy{Kind: KindSpec, Spec: testSpec(t, engineSpec)}, start, start.Add(40*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	rec := waitDone(t, svc, id)
	var rep Metrics
	if err := json.Unmarshal(rec.Report, &rep); rec.Status != StatusDone || err != nil || rep.Trades == 0 {
		t.Fatalf("rec %+v err %v", rec, err)
	}
	var rows int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM strategy.backtest_trades WHERE backtest_id = $1`, id).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 2*rep.Trades {
		t.Fatalf("rows %d for %d trades", rows, rep.Trades)
	}
}

func TestServiceRecordsFailure(t *testing.T) {
	pool := testPool(t)
	svc := NewService(context.Background(), pool, Engine{History: &fakeHistory{err: errors.New("market data down")}, InitialEquity: 1000})
	id, err := svc.Start(context.Background(), Strategy{Kind: KindSpec, Spec: testSpec(t, engineSpec)}, start, start)
	if err != nil {
		t.Fatal(err)
	}
	rec := waitDone(t, svc, id)
	if rec.Status != StatusFailed || rec.Error == "" {
		t.Fatalf("%+v", rec)
	}
}

type blockingHistory struct {
	mu      sync.Mutex
	running int
	peak    int
	release chan struct{}
}

func (b *blockingHistory) History(context.Context, string, string, time.Time, time.Time) ([]eval.Candle, error) {
	b.mu.Lock()
	b.running++
	b.peak = max(b.peak, b.running)
	b.mu.Unlock()
	<-b.release
	b.mu.Lock()
	b.running--
	b.mu.Unlock()
	return rampCandles(10), nil
}

func TestConcurrentBacktestsAreBounded(t *testing.T) {
	pool := testPool(t)
	hist := &blockingHistory{release: make(chan struct{})}
	svc := NewService(context.Background(), pool, Engine{History: hist, InitialEquity: 1000})
	ids := make([]int64, 0, MAX_CONCURRENT_RUNS+2)
	for range MAX_CONCURRENT_RUNS + 2 {
		id, err := svc.Start(context.Background(), Strategy{Kind: KindSpec, Spec: testSpec(t, engineSpec)}, start, start)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	time.Sleep(300 * time.Millisecond)
	close(hist.release)
	for _, id := range ids {
		waitDone(t, svc, id)
	}
	if hist.peak != MAX_CONCURRENT_RUNS {
		t.Fatalf("peak concurrency %d", hist.peak)
	}
}

func TestEngineRejectsTooManyBars(t *testing.T) {
	eng := Engine{History: &fakeHistory{candles: rampCandles(spec.MAX_BARS + 1)}, InitialEquity: 1000}
	if _, err := eng.Run(context.Background(), Strategy{Kind: KindSpec, Spec: testSpec(t, engineSpec)}, start, start); !errors.Is(err, ErrTooManyBars) {
		t.Fatalf("err %v", err)
	}
}

func TestGetUnknownBacktest(t *testing.T) {
	svc := NewService(context.Background(), testPool(t), Engine{})
	if _, err := svc.Get(context.Background(), 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err %v", err)
	}
}
