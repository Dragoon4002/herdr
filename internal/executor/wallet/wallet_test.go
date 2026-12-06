package wallet

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/snehendu098/herdr/internal/executor/exectest"
)

const (
	pass = "correct horse battery staple"
	// Well-known throwaway key from the go-ethereum docs; never funded.
	testKey  = "b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291"
	testAddr = "0x71562b71999873DB5b286dF957af199Ec94617F7"
)

func TestSealOpenRoundTrip(t *testing.T) {
	secret := []byte("secret-material")
	sealed, params, err := seal(secret, pass)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, secret) {
		t.Fatal("plaintext visible in ciphertext")
	}
	got, err := open(sealed, params, pass)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("open %q %v", got, err)
	}
	if _, err := open(sealed, params, "wrong passphrase!!"); !errors.Is(err, ErrBadPassphrase) {
		t.Fatalf("wrong pass err %v", err)
	}
}

func TestImportLockUnlock(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	w := New(pool)
	if _, err := w.Import(ctx, testKey, "0.0.1234", "short"); !errors.Is(err, ErrWeakPassphrase) {
		t.Fatalf("weak pass err %v", err)
	}
	info, err := w.Import(ctx, "0x"+testKey, "0.0.1234", pass)
	if err != nil {
		t.Fatal(err)
	}
	if info.EVMAddress != testAddr || info.AccountID != "0.0.1234" || info.Locked {
		t.Fatalf("info %+v", info)
	}
	if _, err := w.Import(ctx, testKey, "", pass); !errors.Is(err, ErrExists) {
		t.Fatalf("second import err %v", err)
	}
	body, _ := json.Marshal(info)
	if strings.Contains(string(body), testKey) {
		t.Fatal("key in info")
	}
	assertNotStoredPlain(t, ctx, w)

	w.Lock()
	if _, err := w.Address(); !errors.Is(err, ErrLocked) {
		t.Fatalf("locked address err %v", err)
	}
	fresh := New(pool)
	if err := fresh.Unlock(ctx, "not the passphrase"); !errors.Is(err, ErrBadPassphrase) {
		t.Fatalf("bad unlock err %v", err)
	}
	if err := fresh.Unlock(ctx, pass); err != nil {
		t.Fatal(err)
	}
	addr, _ := fresh.Address()
	if addr != common.HexToAddress(testAddr) {
		t.Fatalf("addr %s", addr.Hex())
	}
}

func assertNotStoredPlain(t *testing.T, ctx context.Context, w *Wallet) {
	t.Helper()
	var ciphertext []byte
	var params string
	_ = w.db.QueryRow(ctx, `SELECT key_ciphertext, kdf_params::text FROM exec.wallet`).Scan(&ciphertext, &params)
	raw, _ := hex.DecodeString(testKey)
	if bytes.Contains(ciphertext, raw) || strings.Contains(params, testKey) {
		t.Fatal("plaintext key stored")
	}
}

func TestGenerateAndSign(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	w := New(pool)
	info, err := w.Generate(ctx, pass)
	if err != nil || info.AccountID != "" || !common.IsHexAddress(info.EVMAddress) {
		t.Fatalf("generate %+v %v", info, err)
	}
	chainID := big.NewInt(HEDERA_MAINNET_CHAIN_ID)
	tx := types.NewTx(&types.LegacyTx{Nonce: 1, GasPrice: big.NewInt(1), Gas: 21000, To: &common.Address{}, Value: big.NewInt(0)})
	signed, err := w.SignEVM(tx, chainID)
	if err != nil {
		t.Fatal(err)
	}
	from, err := types.Sender(types.LatestSignerForChainID(chainID), signed)
	if err != nil || from != common.HexToAddress(info.EVMAddress) {
		t.Fatalf("sender %s want %s (%v)", from.Hex(), info.EVMAddress, err)
	}
}

func TestHederaSigner(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	w := New(pool)
	if _, err := w.Import(ctx, testKey, "0.0.1234", pass); err != nil {
		t.Fatal(err)
	}
	pub, sign, err := w.HederaOperator()
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("hedera body bytes")
	sig := sign(msg)
	if !pub.VerifySignedMessage(msg, sig) {
		t.Fatal("signature does not verify")
	}
	compressed := crypto.CompressPubkey(&mustKey(t).PublicKey)
	if !bytes.Equal(pub.BytesRaw(), compressed) {
		t.Fatal("public key mismatch")
	}
	w.Lock()
	if sign(msg) != nil {
		t.Fatal("locked wallet still signs")
	}
}

func mustKey(t *testing.T) *ecdsa.PrivateKey {
	k, err := crypto.HexToECDSA(testKey)
	if err != nil {
		t.Fatal(err)
	}
	return k
}
