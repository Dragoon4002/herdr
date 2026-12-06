package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/hedera"
)

func unknownOrder(t *testing.T, pool *pgxpool.Pool, hash string, age time.Duration) int64 {
	t.Helper()
	ctx := context.Background()
	var order ledger.Order
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var err error
		if order, err = ledger.CreateOrder(ctx, tx, buy("1000000"), trade.Live, ledger.StatusSubmitted); err != nil {
			return err
		}
		if err = ledger.MarkUnknown(ctx, tx, order.ID, hash); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE exec.orders SET created_at = now() - $2::interval WHERE id = $1`, order.ID, age.String())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return order.ID
}

func TestReconcileSettlesUnknownOrders(t *testing.T) {
	_, pool := newEngine(t)
	ctx := context.Background()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/contracts/results/0xmined", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"result":"SUCCESS"}`))
	})
	mux.HandleFunc("GET /api/v1/contracts/results/0xreverted", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"result":"CONTRACT_REVERT_EXECUTED"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mined := unknownOrder(t, pool, "0xmined", time.Minute)
	reverted := unknownOrder(t, pool, "0xreverted", time.Minute)
	lost := unknownOrder(t, pool, "0xlost", time.Hour)
	fresh := unknownOrder(t, pool, "0xfresh", time.Second)
	live := &Live{DB: pool, Mirror: hedera.Mirror{BaseURL: srv.URL, HTTP: srv.Client()}}
	if err := live.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	want := map[int64]string{mined: ledger.StatusFilled, reverted: ledger.StatusFailed, lost: ledger.StatusFailed, fresh: ledger.StatusUnknown}
	for id, status := range want {
		if got, _ := ledger.GetOrder(ctx, pool, id); got.Status != status {
			t.Errorf("order %d: %s, want %s", id, got.Status, status)
		}
	}
}
