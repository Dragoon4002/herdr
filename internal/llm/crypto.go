package llm

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

const (
	SALT_SIZE    = 16
	KEY_SIZE     = 32
	ARGON_TIME   = 1
	ARGON_MEMORY = 64 * 1024
	ARGON_LANES  = 4
)

var ErrCiphertext = errors.New("llm: ciphertext invalid")

type Cipher interface {
	Seal(plaintext []byte) ([]byte, error)
	Open(sealed []byte) ([]byte, error)
}

type passphraseCipher struct{ passphrase []byte }

// Salt travels with each ciphertext so the passphrase alone recovers every secret.
func NewPassphraseCipher(passphrase string) Cipher {
	return passphraseCipher{passphrase: []byte(passphrase)}
}

func (c passphraseCipher) Seal(plaintext []byte) ([]byte, error) {
	salt := make([]byte, SALT_SIZE)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	aead, err := c.aead(salt)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append(salt, nonce...)
	return aead.Seal(out, nonce, plaintext, nil), nil
}

func (c passphraseCipher) Open(sealed []byte) ([]byte, error) {
	if len(sealed) < SALT_SIZE {
		return nil, ErrCiphertext
	}
	aead, err := c.aead(sealed[:SALT_SIZE])
	if err != nil {
		return nil, err
	}
	rest := sealed[SALT_SIZE:]
	if len(rest) < aead.NonceSize() {
		return nil, ErrCiphertext
	}
	plain, err := aead.Open(nil, rest[:aead.NonceSize()], rest[aead.NonceSize():], nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCiphertext, err)
	}
	return plain, nil
}

func (c passphraseCipher) aead(salt []byte) (cipher.AEAD, error) {
	key := argon2.IDKey(c.passphrase, salt, ARGON_TIME, ARGON_MEMORY, ARGON_LANES, KEY_SIZE)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
