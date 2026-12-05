package db

import (
	"context"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/ethereum/go-ethereum/crypto"
)

func TestPending(t *testing.T) {
	for _, c := range []struct {
		name    string
		files   []string
		applied map[string]bool
		want    []string
	}{
		{"fresh, sorted", []string{"002_b.sql", "001_a.sql"}, nil, []string{"001_a.sql", "002_b.sql"}},
		{"skips applied", []string{"001_a.sql", "002_b.sql"}, map[string]bool{"001_a.sql": true}, []string{"002_b.sql"}},
		{"all applied", []string{"001_a.sql"}, map[string]bool{"001_a.sql": true}, []string{}},
		{"ignores non-sql", []string{"README.md", "001_a.sql"}, nil, []string{"001_a.sql"}},
	} {
		if got := pending(c.files, c.applied); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestCheckText(t *testing.T) {
	h := crypto.Keccak256Hash([]byte("spec"))
	for _, c := range []struct {
		text string
		hash [32]byte
		ok   bool
	}{
		{"spec", h, true},
		{"spec ", h, false},
		{"", h, false},
		{"", crypto.Keccak256Hash(nil), true},
	} {
		if err := CheckText(c.text, c.hash); (err == nil) != c.ok {
			t.Errorf("CheckText(%q) = %v", c.text, err)
		}
	}
}

func TestMigrate(t *testing.T) {
	pool := Scratch(t)
	ctx := context.Background()
	fsys := fstest.MapFS{
		"m/001_a.sql": {Data: []byte("create table a (x int)")},
		"m/002_b.sql": {Data: []byte("create table b (x int)")},
	}
	for range 2 { // second run is a no-op
		if err := Migrate(ctx, pool, fsys); err != nil {
			t.Fatal(err)
		}
	}
	fsys["m/003_bad.sql"] = &fstest.MapFile{Data: []byte("create table a (x int)")}
	if Migrate(ctx, pool, fsys) == nil {
		t.Fatal("duplicate table migration should fail")
	}
	var n int
	pool.QueryRow(ctx, "select count(*) from schema_migrations").Scan(&n)
	if n != 2 {
		t.Fatalf("applied %d, want 2 (failed migration rolled back)", n)
	}
	if err := Migrate(ctx, pool, Migrations); err != nil {
		t.Fatal("real migrations:", err)
	}
}
