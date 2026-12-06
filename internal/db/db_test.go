package db

import (
	"context"
	"sync"
	"testing"

	"github.com/snehendu098/herdr/internal/db/dbtest"
)

func TestMigrateCreatesAllSchemas(t *testing.T) {
	ctx := context.Background()
	pool, err := Connect(ctx, dbtest.StartPostgres(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var count int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.schemata
		WHERE schema_name IN ('shared','market','exec','strategy','agent')`).Scan(&count)
	if err != nil || count != 5 {
		t.Fatalf("schemas = %d, err %v", count, err)
	}
	var mode string
	if err := pool.QueryRow(ctx, `SELECT current FROM exec.mode`).Scan(&mode); err != nil || mode != "paper" {
		t.Fatalf("default mode = %q, err %v", mode, err)
	}
}

func TestConcurrentMigrateIsSafe(t *testing.T) {
	ctx := context.Background()
	url := dbtest.StartPostgres(t)
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pool, err := Connect(ctx, url)
			if err != nil {
				errs <- err
				return
			}
			defer pool.Close()
			errs <- Migrate(ctx, pool)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent migrate: %v", err)
		}
	}
}
