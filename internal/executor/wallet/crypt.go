package wallet

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

// RFC 9106 second recommended profile: fits small servers while staying memory-hard.
const (
	ARGON_TIME       = 3
	ARGON_MEMORY_KIB = 64 * 1024
	ARGON_THREADS    = 4
	KEY_LEN          = 32
	SALT_LEN         = 16
	MIN_PASSPHRASE   = 12
)

var (
	ErrBadPassphrase  = errors.New("wallet: wrong passphrase")
	ErrWeakPassphrase = fmt.Errorf("wallet: passphrase must be at least %d characters", MIN_PASSPHRASE)
)

type kdfParams struct {
	Algo      string `json:"algo"`
	Salt      []byte `json:"salt"`
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memory_kib"`
	Threads   uint8  `json:"threads"`
	Nonce     []byte `json:"nonce"`
}

func seal(plaintext []byte, passphrase string) ([]byte, kdfParams, error) {
	params := kdfParams{Algo: "argon2id+aes-256-gcm", Time: ARGON_TIME, MemoryKiB: ARGON_MEMORY_KIB, Threads: ARGON_THREADS}
	params.Salt = randomBytes(SALT_LEN)
	aead, err := newAEAD(passphrase, params)
	if err != nil {
		return nil, kdfParams{}, err
	}
	params.Nonce = randomBytes(aead.NonceSize())
	return aead.Seal(nil, params.Nonce, plaintext, []byte(params.Algo)), params, nil
}

func open(ciphertext []byte, params kdfParams, passphrase string) ([]byte, error) {
	aead, err := newAEAD(passphrase, params)
	if err != nil {
		return nil, err
	}
	plaintext, err := aead.Open(nil, params.Nonce, ciphertext, []byte(params.Algo))
	if err != nil {
		return nil, ErrBadPassphrase
	}
	return plaintext, nil
}

func newAEAD(passphrase string, params kdfParams) (cipher.AEAD, error) {
	key := argon2.IDKey([]byte(passphrase), params.Salt, params.Time, params.MemoryKiB, params.Threads, KEY_LEN)
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("wallet: cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}
