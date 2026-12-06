package backtest

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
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

func TestGetUnknownBacktest(t *testing.T) {
	svc := NewService(context.Background(), testPool(t), Engine{})
	if _, err := svc.Get(context.Background(), 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err %v", err)
	}
}
