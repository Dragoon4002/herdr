package sodax

import (
	"context"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/ledger"
)

func TestSolvedWithoutTransferStaysUnknown(t *testing.T) {
	pool := exectest.Pool(t)
	v, _, _, _ := venueWith(t, pool, &api{finalStatus: "solved"}, 0)
	v.SettleTimeout = 20 * time.Millisecond
	ctx := context.Background()
	order := liveOrder(t, pool)
	p, err := v.Submit(ctx, order, 100, "180")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Settle(ctx, p); err != nil {
		t.Fatal(err)
	}
	if got, _ := ledger.GetOrder(ctx, pool, order.ID); got.Status != ledger.StatusUnknown {
		t.Fatalf("status %s", got.Status)
	}
}

func TestTimeoutRechecksStatusBeforeCancel(t *testing.T) {
	pool := exectest.Pool(t)
	a := &api{finalStatus: "solved", relayingFor: 2}
	v, _, _ := venue(t, pool, a)
	v.SettleTimeout = time.Nanosecond
	ctx := context.Background()
	order := liveOrder(t, pool)
	p, err := v.Submit(ctx, order, 100, "180")
	if err != nil {
		t.Fatal(err)
	}
	a.polls.Store(1)
	if err := v.Settle(ctx, p); err != nil {
		t.Fatal(err)
	}
	got, _ := ledger.GetOrder(ctx, pool, order.ID)
	if a.cancels.Load() != 0 || got.Status != ledger.StatusFilled {
		t.Fatalf("cancels %d status %s", a.cancels.Load(), got.Status)
	}
}

func TestPendingSettlesResumeAfterRestart(t *testing.T) {
	pool := exectest.Pool(t)
	v, _, _ := venue(t, pool, &api{finalStatus: "solved"})
	ctx := context.Background()
	order := liveOrder(t, pool)
	if _, err := v.Submit(ctx, order, 100, "180"); err != nil {
		t.Fatal(err)
	}
	pending, err := v.Resumable(ctx)
	if err != nil || len(pending) != 1 || pending[0].Order.ID != order.ID || len(pending[0].Intent) == 0 {
		t.Fatalf("resumable %+v %v", pending, err)
	}
	if err := v.Settle(ctx, pending[0]); err != nil {
		t.Fatal(err)
	}
	if got, _ := ledger.GetOrder(ctx, pool, order.ID); got.Status != ledger.StatusFilled {
		t.Fatalf("status %s", got.Status)
	}
}
