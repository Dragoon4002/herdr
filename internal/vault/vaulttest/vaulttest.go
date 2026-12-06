package vaulttest

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/snehendu098/herdr/internal/vault"
)

func New(t *testing.T) *vault.Vault {
	t.Helper()
	path := filepath.Join(t.TempDir(), "master.key")
	if err := os.WriteFile(path, bytes.Repeat([]byte{1}, vault.KEY_SIZE), 0o400); err != nil {
		t.Fatal(err)
	}
	v, err := vault.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
