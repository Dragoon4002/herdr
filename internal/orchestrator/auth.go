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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/argon2"

	"github.com/snehendu098/herdr/internal/redisx"
)

const (
	SESSION_COOKIE     = "herdr_session"
	SESSION_TTL        = 7 * 24 * time.Hour
	SESSION_PREFIX     = "orchestrator:session:"
	LOGIN_LIMIT        = 5
	LOGIN_GLOBAL_LIMIT = 30
	LOGIN_WINDOW       = time.Minute
	LOGIN_RL_KEY       = "orchestrator:login"
	MIN_PASSPHRASE     = 8
	SALT_BYTES         = 16
	HASH_BYTES         = 32
	ARGON_PASSES       = 3
	ARGON_MEMORY_KIB   = 64 * 1024
	ARGON_LANES        = 4
	PRINCIPAL_HEADER   = "X-Herdr-Principal"
	PRINCIPAL_HUMAN    = "human"
	PRINCIPAL_AGENT    = "agent:"
)

var (
	ErrBadPassphrase    = errors.New("orchestrator: wrong passphrase")
	ErrLoginRateLimited = errors.New("orchestrator: too many login attempts")
	ErrSetupRequired    = errors.New("orchestrator: no passphrase set yet; call POST /auth/setup")
	ErrAlreadySetUp     = errors.New("orchestrator: passphrase already set")
	ErrWeakPassphrase   = fmt.Errorf("orchestrator: passphrase needs at least %d characters", MIN_PASSPHRASE)
	errBadArgonHash     = errors.New("orchestrator: malformed argon2id hash")
)

type Auth struct {
	redis  *redis.Client
	pool   *pgxpool.Pool
	perIP  redisx.RateLimiter
	global redisx.RateLimiter
	setup  setupCode
}

func NewAuth(client *redis.Client, pool *pgxpool.Pool) *Auth {
	return &Auth{
		redis: client, pool: pool,
		perIP:  redisx.RateLimiter{Client: client, Provider: LOGIN_RL_KEY + ":ip", Limit: LOGIN_LIMIT, Window: LOGIN_WINDOW},
		global: redisx.RateLimiter{Client: client, Provider: LOGIN_RL_KEY, Limit: LOGIN_GLOBAL_LIMIT, Window: LOGIN_WINDOW},
	}
}

// allowLogin checks the per-IP window first so one noisy client cannot drain the global ceiling.
func (a *Auth) allowLogin(ctx context.Context, ip string) error {
	perIP := a.perIP
	perIP.Provider += ":" + ip
	for _, limiter := range []redisx.RateLimiter{perIP, a.global} {
		allowed, err := limiter.Allow(ctx)
		if err != nil {
			return err
		}
		if !allowed {
			return ErrLoginRateLimited
		}
	}
	return nil
}

// Setup stores the first passphrase as an argon2id hash and opens a session; it never overwrites.
func (a *Auth) Setup(ctx context.Context, passphrase, code string) (string, error) {
	if len(passphrase) < MIN_PASSPHRASE {
		return "", ErrWeakPassphrase
	}
	if err := a.checkSetupCode(ctx, code); err != nil {
		return "", err
	}
	hash, err := hashPassphrase(passphrase)
	if err != nil {
		return "", err
	}
	tag, err := a.pool.Exec(ctx, `INSERT INTO agent.auth (passphrase_hash) VALUES ($1) ON CONFLICT DO NOTHING`, hash)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrAlreadySetUp
	}
	a.clearSetupCode()
	return a.newSession(ctx)
}

func (a *Auth) passphraseHash(ctx context.Context) (string, error) {
	var hash string
	err := a.pool.QueryRow(ctx, `SELECT passphrase_hash FROM agent.auth`).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrSetupRequired
	}
	return hash, err
}

func (a *Auth) IsSetUp(ctx context.Context) (bool, error) {
	_, err := a.passphraseHash(ctx)
	if errors.Is(err, ErrSetupRequired) {
		return false, nil
	}
	return err == nil, err
}

// Login returns a fresh session secret; only its hash is stored server-side.
func (a *Auth) Login(ctx context.Context, ip, passphrase string) (string, error) {
	hash, err := a.passphraseHash(ctx)
	if err != nil {
		return "", err
	}
	if err := a.allowLogin(ctx, ip); err != nil {
		return "", err
	}
	ok, err := argonMatches(hash, passphrase)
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

func hashPassphrase(passphrase string) (string, error) {
	salt := make([]byte, SALT_BYTES)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(passphrase), salt, ARGON_PASSES, ARGON_MEMORY_KIB, ARGON_LANES, HASH_BYTES)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, ARGON_MEMORY_KIB, ARGON_PASSES, ARGON_LANES,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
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
