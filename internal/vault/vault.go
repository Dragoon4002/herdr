package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
)

const (
	KEY_SIZE         = 32
	DEFAULT_KEY_PATH = "/run/herdr/master.key"
)

var ErrDecrypt = errors.New("vault: decrypt failed")

type Vault struct{ aead cipher.AEAD }

func Load(path string) (*Vault, error) {
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("vault: read key: %w", err)
	}
	if len(key) != KEY_SIZE {
		return nil, fmt.Errorf("vault: key must be %d bytes", KEY_SIZE)
	}
	block, err := aes.NewCipher(key)
	clear(key)
	if err != nil {
		return nil, fmt.Errorf("vault: cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("vault: gcm: %w", err)
	}
	return &Vault{aead: aead}, nil
}

// The name is the AAD, so a ciphertext copied onto another secret's row fails to open.
func (v *Vault) Seal(name string, plaintext []byte) ([]byte, error) {
	nonce := make([]byte, v.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("vault: nonce: %w", err)
	}
	return v.aead.Seal(nonce, nonce, plaintext, []byte(name)), nil
}

func (v *Vault) Open(name string, blob []byte) ([]byte, error) {
	size := v.aead.NonceSize()
	if len(blob) < size {
		return nil, ErrDecrypt
	}
	plaintext, err := v.aead.Open(nil, blob[:size], blob[size:], []byte(name))
	if err != nil {
		return nil, ErrDecrypt
	}
	return plaintext, nil
}
