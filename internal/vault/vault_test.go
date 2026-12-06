package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newVault(t *testing.T) *Vault {
	t.Helper()
	path := filepath.Join(t.TempDir(), "master.key")
	if err := os.WriteFile(path, bytes.Repeat([]byte{7}, KEY_SIZE), 0o400); err != nil {
		t.Fatal(err)
	}
	v, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSealOpenRoundTrip(t *testing.T) {
	v := newVault(t)
	blob, err := v.Seal("sodax_api_key", []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(blob, []byte("secret")) {
		t.Fatal("plaintext visible in ciphertext")
	}
	got, err := v.Open("sodax_api_key", blob)
	if err != nil || string(got) != "secret" {
		t.Fatalf("open = %q, %v", got, err)
	}
}

func TestCiphertextBoundToName(t *testing.T) {
	v := newVault(t)
	blob, _ := v.Seal("sodax_api_key", []byte("secret"))
	if _, err := v.Open("hedera_rpc_url", blob); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("swapped name accepted: %v", err)
	}
}

func TestNonceIsFresh(t *testing.T) {
	v := newVault(t)
	a, _ := v.Seal("k", []byte("same"))
	b, _ := v.Seal("k", []byte("same"))
	if bytes.Equal(a, b) {
		t.Fatal("identical ciphertexts: nonce reused")
	}
}

func TestLoadRejectsBadKeyFile(t *testing.T) {
	dir := t.TempDir()
	short := filepath.Join(dir, "short.key")
	_ = os.WriteFile(short, []byte("tooshort"), 0o400)
	if _, err := Load(short); err == nil {
		t.Fatal("short key accepted")
	}
	if _, err := Load(filepath.Join(dir, "missing.key")); err == nil {
		t.Fatal("missing key accepted")
	}
}
