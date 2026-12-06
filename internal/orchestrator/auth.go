package orchestrator

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/argon2"

	"github.com/snehendu098/herdr/internal/redisx"
)

const (
	SESSION_COOKIE   = "herdr_session"
	SESSION_TTL      = 7 * 24 * time.Hour
	SESSION_PREFIX   = "orchestrator:session:"
	LOGIN_LIMIT      = 5
	LOGIN_WINDOW     = time.Minute
	LOGIN_RL_KEY     = "orchestrator:login"
	ARGON2ID_PREFIX  = "$argon2id$"
	PRINCIPAL_HEADER = "X-Herdr-Principal"
	PRINCIPAL_HUMAN  = "human"
	PRINCIPAL_AGENT  = "agent:"
)

var (
	ErrBadPassphrase     = errors.New("orchestrator: wrong passphrase")
	ErrLoginRateLimited  = errors.New("orchestrator: too many login attempts")
	ErrAuthNotConfigured = errors.New("orchestrator: HERDR_MASTER_PASSPHRASE not set")
	errBadArgonHash      = errors.New("orchestrator: malformed argon2id hash")
)

type Auth struct {
	redis      *redis.Client
	passphrase string
	limiter    redisx.RateLimiter
}

func NewAuth(client *redis.Client, passphrase string) *Auth {
	// ponytail: one global login window, per-IP keys if lockout-by-attacker becomes a problem.
	limiter := redisx.RateLimiter{Client: client, Provider: LOGIN_RL_KEY, Limit: LOGIN_LIMIT, Window: LOGIN_WINDOW}
	return &Auth{redis: client, passphrase: passphrase, limiter: limiter}
}

// Login returns a fresh session secret; only its hash is stored server-side.
func (a *Auth) Login(ctx context.Context, passphrase string) (string, error) {
	if a.passphrase == "" {
		return "", ErrAuthNotConfigured
	}
	allowed, err := a.limiter.Allow(ctx)
	if err != nil {
		return "", err
	}
	if !allowed {
		return "", ErrLoginRateLimited
	}
	ok, err := passphraseMatches(a.passphrase, passphrase)
	if err != nil || !ok {
		return "", errors.Join(ErrBadPassphrase, err)
	}
	return a.newSession(ctx)
}

func (a *Auth) newSession(ctx context.Context) (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	session := hex.EncodeToString(secret)
	return session, a.redis.Set(ctx, sessionKey(session), "1", SESSION_TTL).Err()
}

func (a *Auth) Logout(ctx context.Context, session string) error {
	return a.redis.Del(ctx, sessionKey(session)).Err()
}

func (a *Auth) Valid(ctx context.Context, session string) bool {
	if session == "" {
		return false
	}
	n, err := a.redis.Exists(ctx, sessionKey(session)).Result()
	return err == nil && n == 1
}

func sessionKey(session string) string {
	sum := sha256.Sum256([]byte(session))
	return SESSION_PREFIX + hex.EncodeToString(sum[:])
}

func passphraseMatches(configured, given string) (bool, error) {
	if strings.HasPrefix(configured, ARGON2ID_PREFIX) {
		return argonMatches(configured, given)
	}
	want, got := sha256.Sum256([]byte(configured)), sha256.Sum256([]byte(given))
	return subtle.ConstantTimeCompare(want[:], got[:]) == 1, nil
}

// argonMatches verifies a PHC string: $argon2id$v=19$m=<KiB>,t=<passes>,p=<lanes>$<salt>$<hash>.
func argonMatches(encoded, given string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 {
		return false, errBadArgonHash
	}
	var memory, passes uint32
	var lanes uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &passes, &lanes); err != nil {
		return false, errBadArgonHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errBadArgonHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, errBadArgonHash
	}
	got := argon2.IDKey([]byte(given), salt, passes, memory, lanes, uint32(len(want)))
	return subtle.ConstantTimeCompare(want, got) == 1, nil
}
