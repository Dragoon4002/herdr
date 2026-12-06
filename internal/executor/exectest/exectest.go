package exectest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
)

const STARTUP_LIMIT = 60 * time.Second

const resetSQL = `TRUNCATE exec.wallet, exec.limits, exec.limit_changes, exec.mode_changes, exec.approvals,
	exec.orders, exec.fills, exec.positions, exec.sodax_intents, exec.hcs_records,
	market.sodax_pairs, market.sodax_tokens, shared.events RESTART IDENTITY CASCADE;
	UPDATE exec.mode SET current = 'paper', paused = false;`

var (
	once    sync.Once
	shared  *pgxpool.Pool
	errBoot error
)

// One container per test binary keeps DB-heavy packages fast; the testcontainers reaper removes it on exit.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if testing.Short() {
		t.Skip("needs docker")
	}
	once.Do(func() { shared, errBoot = boot(context.Background()) })
	if errBoot != nil {
		t.Fatalf("boot postgres: %v", errBoot)
	}
	if _, err := shared.Exec(context.Background(), resetSQL); err != nil {
		t.Fatalf("reset: %v", err)
	}
	return shared
}

func boot(ctx context.Context) (*pgxpool.Pool, error) {
	container, err := postgres.Run(ctx, dbtest.POSTGRES_IMAGE,
		postgres.WithDatabase("herdr"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").
			WithOccurrence(2).WithStartupTimeout(STARTUP_LIMIT)),
	)
	if err != nil {
		return nil, err
	}
	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, err
	}
	pool, err := db.Connect(ctx, url)
	if err != nil {
		return nil, err
	}
	return pool, db.Migrate(ctx, pool)
}
