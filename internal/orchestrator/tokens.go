package orchestrator

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const TOKEN_PREFIX = "hdr_"

type AgentToken struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Client     string     `json:"client"`
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

// CreateToken returns the plaintext once; only its SHA-256 is stored.
func (s *Store) CreateToken(ctx context.Context, name, client string, scopes []string) (AgentToken, string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return AgentToken{}, "", err
	}
	plain := TOKEN_PREFIX + hex.EncodeToString(secret)
	var t AgentToken
	err := s.pool.QueryRow(ctx, `INSERT INTO agent.api_tokens (name, client, scopes, hash) VALUES ($1, $2, $3, $4)
		RETURNING id, name, client, scopes, created_at, last_used_at, revoked_at`, name, client, orEmpty(scopes), hashToken(plain)).
		Scan(&t.ID, &t.Name, &t.Client, &t.Scopes, &t.CreatedAt, &t.LastUsedAt, &t.RevokedAt)
	return t, plain, err
}

func (s *Store) Tokens(ctx context.Context) ([]AgentToken, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, client, scopes, created_at, last_used_at, revoked_at FROM agent.api_tokens ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AgentToken])
}

func (s *Store) RevokeToken(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agent.api_tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Authenticate resolves a live token to its id and stamps last use.
func (s *Store) Authenticate(ctx context.Context, plain string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `UPDATE agent.api_tokens SET last_used_at = now() WHERE hash = $1 AND revoked_at IS NULL RETURNING id`,
		hashToken(plain)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

func (s *Store) TokenClient(ctx context.Context, id int64) (string, error) {
	var client string
	err := s.pool.QueryRow(ctx, `SELECT client FROM agent.api_tokens WHERE id = $1 AND revoked_at IS NULL`, id).Scan(&client)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return client, err
}

func hashToken(plain string) []byte {
	sum := sha256.Sum256([]byte(plain))
	return sum[:]
}
