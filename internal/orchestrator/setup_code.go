package orchestrator

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"errors"
	"strings"
	"sync"
)

const (
	SETUP_CODE_LEN   = 10
	setupCodeEntropy = 7 // bytes; base32 of 7 bytes is 12 chars, trimmed to 50 bits
)

var ErrBadSetupCode = errors.New("orchestrator: missing or wrong setup code; see the orchestrator log")

// setupCode keeps only the SHA-256 of the one-time code; nil once used or never issued.
type setupCode struct {
	mu   sync.Mutex
	hash []byte
}

// PrepareSetup issues a fresh code while no passphrase exists; it returns "" once set up.
func (a *Auth) PrepareSetup(ctx context.Context) (string, error) {
	set, err := a.IsSetUp(ctx)
	if err != nil || set {
		return "", err
	}
	raw := make([]byte, setupCodeEntropy)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	code := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)[:SETUP_CODE_LEN]
	a.setup.mu.Lock()
	defer a.setup.mu.Unlock()
	a.setup.hash = hashSetupCode(code)
	return code, nil
}

func (a *Auth) checkSetupCode(ctx context.Context, code string) error {
	set, err := a.IsSetUp(ctx)
	if err != nil {
		return err
	}
	if set {
		return ErrAlreadySetUp
	}
	a.setup.mu.Lock()
	defer a.setup.mu.Unlock()
	if a.setup.hash == nil || subtle.ConstantTimeCompare(a.setup.hash, hashSetupCode(code)) != 1 {
		return ErrBadSetupCode
	}
	return nil
}

func (a *Auth) clearSetupCode() {
	a.setup.mu.Lock()
	defer a.setup.mu.Unlock()
	a.setup.hash = nil
}

// Codes are typed by hand from a log line, so case and stray spaces are forgiven.
func hashSetupCode(code string) []byte {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return sum[:]
}
