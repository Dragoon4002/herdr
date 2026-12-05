// Postgres store shared by api and orchestrator: pool + embedded SQL migrations applied at startup.
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var Migrations embed.FS

var ErrHash = errors.New("text does not match onchain hash")

// spec/output text is stored only if it is the preimage of the onchain hash
func CheckText(text string, onchain [32]byte) error {
	if crypto.Keccak256Hash([]byte(text)) != onchain {
		return ErrHash
	}
	return nil
}

// Waits up to 30s for the server (dev container may still be starting), then migrates.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	if url == "" {
		return nil, errors.New("DATABASE_URL not set")
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	for i := 0; ; i++ {
		if err = pool.Ping(ctx); err == nil || i == 60 {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if err == nil {
		err = Migrate(ctx, pool, Migrations)
	}
	if err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// sorted *.sql not yet applied
func pending(names []string, applied map[string]bool) []string {
	out := []string{}
	for _, n := range names {
		if strings.HasSuffix(n, ".sql") && !applied[n] {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// One tx under an advisory lock: api and orchestrator migrate concurrently at startup.
func Migrate(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
	files, err := fs.Glob(fsys, "*/*.sql")
	if err != nil {
		return err
	}
	byName := map[string]string{}
	for _, f := range files {
		byName[path.Base(f)] = f
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(7001);
			create table if not exists schema_migrations (version text primary key, applied_at timestamptz not null default now())`); err != nil {
			return err
		}
		rows, _ := tx.Query(ctx, `select version from schema_migrations`)
		done, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		applied := map[string]bool{}
		for _, v := range done {
			applied[v] = true
		}
		for _, name := range pending(slices.Collect(maps.Keys(byName)), applied) {
			sql, err := fs.ReadFile(fsys, byName[name])
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("migration %s: %w", name, err)
			}
			if _, err := tx.Exec(ctx, `insert into schema_migrations (version) values ($1)`, name); err != nil {
				return err
			}
		}
		return nil
	})
}
