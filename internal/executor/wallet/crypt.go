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
	MIN_MEMORY_KIB   = 8 * 1024
	MAX_MEMORY_KIB   = 1024 * 1024
	MAX_TIME         = 16
	ALGO             = "argon2id+aes-256-gcm"
	// Version 2 binds the KDF params into the GCM additional data.
	PARAMS_VERSION = 2
)

var (
	ErrBadPassphrase  = errors.New("wallet: wrong passphrase")
	ErrWeakPassphrase = fmt.Errorf("wallet: passphrase must be at least %d characters", MIN_PASSPHRASE)
	ErrBadParams      = errors.New("wallet: stored KDF parameters out of range")
)

type kdfParams struct {
	Algo      string `json:"algo"`
	Salt      []byte `json:"salt"`
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memory_kib"`
	Threads   uint8  `json:"threads"`
	Nonce     []byte `json:"nonce"`
	Version   int    `json:"v,omitempty"`
}

// Legacy (v1) rows authenticated only the algo name.
func (p kdfParams) aad() []byte {
	if p.Version < PARAMS_VERSION {
		return []byte(p.Algo)
	}
	return fmt.Appendf(nil, "%s|v%d|t%d|m%d|p%d|%x", p.Algo, p.Version, p.Time, p.MemoryKiB, p.Threads, p.Salt)
}

// Rejects params that would panic argon2 or let a tampered row exhaust memory.
func (p kdfParams) valid() bool {
	return p.Algo == ALGO && len(p.Salt) == SALT_LEN && p.Threads > 0 && p.Time > 0 && p.Time <= MAX_TIME &&
		p.MemoryKiB >= MIN_MEMORY_KIB && p.MemoryKiB <= MAX_MEMORY_KIB
}

func seal(plaintext []byte, passphrase string) ([]byte, kdfParams, error) {
	params := kdfParams{Algo: ALGO, Time: ARGON_TIME, MemoryKiB: ARGON_MEMORY_KIB, Threads: ARGON_THREADS, Version: PARAMS_VERSION}
	params.Salt = randomBytes(SALT_LEN)
	aead, err := newAEAD(passphrase, params)
	if err != nil {
		return nil, kdfParams{}, err
	}
	params.Nonce = randomBytes(aead.NonceSize())
	return aead.Seal(nil, params.Nonce, plaintext, params.aad()), params, nil
}

func open(ciphertext []byte, params kdfParams, passphrase string) ([]byte, error) {
	if !params.valid() {
		return nil, ErrBadParams
	}
	aead, err := newAEAD(passphrase, params)
	if err != nil {
		return nil, err
	}
	if len(params.Nonce) != aead.NonceSize() {
		return nil, ErrBadParams
	}
	plaintext, err := aead.Open(nil, params.Nonce, ciphertext, params.aad())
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
