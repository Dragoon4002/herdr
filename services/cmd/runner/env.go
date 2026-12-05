package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

var envKey []byte // PAYCALL_ENV_KEY, 32 bytes

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func gcm() cipher.AEAD {
	b, err := aes.NewCipher(envKey)
	if err != nil {
		panic(err)
	}
	g, _ := cipher.NewGCM(b)
	return g
}

// nonce || ciphertext
func seal(env map[string]string) []byte {
	plain, _ := json.Marshal(env)
	g := gcm()
	nonce := make([]byte, g.NonceSize())
	rand.Read(nonce)
	return g.Seal(nonce, nonce, plain, nil)
}

func unseal(b []byte) (map[string]string, error) {
	env := map[string]string{}
	if len(b) == 0 {
		return env, nil
	}
	g := gcm()
	if len(b) < g.NonceSize() {
		return nil, errors.New("env ciphertext too short")
	}
	plain, err := g.Open(nil, b[:g.NonceSize()], b[g.NonceSize():], nil)
	if err != nil {
		return nil, err
	}
	return env, json.Unmarshal(plain, &env)
}

// Derived, not stored: the gateway recomputes it per request, so no plaintext token sits in Postgres.
func sessionToken(id int64) string {
	m := hmac.New(sha256.New, envKey)
	fmt.Fprintf(m, "paycall-session:%d", id)
	return hex.EncodeToString(m.Sum(nil))
}

func tokenHash(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func checkKeys[V any](env map[string]V) error {
	for k := range env {
		if !envName.MatchString(k) {
			return fmt.Errorf("bad env name %q", k)
		}
		if strings.HasPrefix(strings.ToUpper(k), "PAYCALL_") {
			return fmt.Errorf("env %s: PAYCALL_* is reserved", k)
		}
	}
	return nil
}

// dev env, then hirer env (only keys the agent declares hirer-settable), then platform vars
func mergeEnv(dev, hirer map[string]string, hirerKeys []string, platform map[string]string) (map[string]string, error) {
	if err := checkKeys(hirer); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for k, v := range dev {
		out[k] = v
	}
	for k, v := range hirer {
		if !slices.Contains(hirerKeys, k) {
			return nil, fmt.Errorf("env %s is not hirer-settable for this agent (allowed: %s)", k, strings.Join(hirerKeys, ","))
		}
		out[k] = v
	}
	for k, v := range platform {
		out[k] = v
	}
	return out, nil
}

// Hirer auth: sign "paycall:<nonce>" (EIP-191) once, get a short-lived bearer.
const (
	nonceTTL = 5 * time.Minute
	tokenTTL = time.Hour
)

type bearer struct {
	addr common.Address
	exp  time.Time
}

var (
	authMu sync.Mutex
	nonces = map[string]time.Time{}
	tokens = map[string]bearer{}
)

func newNonce() string {
	n := randHex(16)
	authMu.Lock()
	defer authMu.Unlock()
	now := time.Now()
	for k, exp := range nonces {
		if now.After(exp) {
			delete(nonces, k)
		}
	}
	nonces[n] = now.Add(nonceTTL)
	return n
}

func recoverSigner(msg string, sig []byte) (common.Address, error) {
	if len(sig) != 65 {
		return common.Address{}, errors.New("signature must be 65 bytes")
	}
	s := slices.Clone(sig)
	if s[64] >= 27 {
		s[64] -= 27
	}
	pub, err := crypto.SigToPub(accounts.TextHash([]byte(msg)), s)
	if err != nil {
		return common.Address{}, err
	}
	return crypto.PubkeyToAddress(*pub), nil
}

// nonce is single-use; address must match the recovered signer
func login(addr common.Address, nonce string, sig []byte) (string, time.Time, error) {
	authMu.Lock()
	exp, ok := nonces[nonce]
	delete(nonces, nonce)
	authMu.Unlock()
	if !ok || time.Now().After(exp) {
		return "", time.Time{}, errors.New("unknown or expired nonce")
	}
	signer, err := recoverSigner("paycall:"+nonce, sig)
	if err != nil {
		return "", time.Time{}, err
	}
	if signer != addr {
		return "", time.Time{}, fmt.Errorf("signature is from %s, not %s", signer.Hex(), addr.Hex())
	}
	t, b := randHex(32), bearer{addr, time.Now().Add(tokenTTL)}
	authMu.Lock()
	defer authMu.Unlock()
	for k, v := range tokens {
		if time.Now().After(v.exp) {
			delete(tokens, k)
		}
	}
	tokens[t] = b
	return t, b.exp, nil
}

func whoami(token string) (common.Address, bool) {
	authMu.Lock()
	defer authMu.Unlock()
	b, ok := tokens[token]
	if !ok || time.Now().After(b.exp) {
		return common.Address{}, false
	}
	return b.addr, true
}
