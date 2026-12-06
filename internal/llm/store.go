package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
)

const (
	EVENT_SOURCE        = "orchestrator"
	NOTIFY_DEDUP_WINDOW = 10 * time.Minute
	TODAY_UTC           = `(now() AT TIME ZONE 'utc')::date`
)

var ErrNoCipher = errors.New("llm: master passphrase not set; cannot store secrets")

type Store struct {
	pool   *pgxpool.Pool
	cipher Cipher
}

type RoleBinding struct {
	Role         string `json:"role"`
	ConnectionID int64  `json:"connection_id"`
	Model        string `json:"model"`
}

type UsageRow struct {
	Connection   string `json:"connection"`
	Role         string `json:"role"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
	Budget       *int64 `json:"budget"`
}

func NewStore(pool *pgxpool.Pool, cipher Cipher) *Store { return &Store{pool: pool, cipher: cipher} }

func (s *Store) CreateConnection(ctx context.Context, c Connection) (int64, error) {
	key, headers, err := s.sealSecrets(c)
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.pool.QueryRow(ctx, `INSERT INTO agent.llm_connections
		(name, type, base_url, key_ciphertext, headers_ciphertext, extra_params, tls_mode, ca_pem, timeout_s, max_concurrency, daily_token_budget)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id`,
		c.Name, c.Type, c.BaseURL, key, headers, orEmptyMap(c.ExtraParams), orDefault(c.TLSMode, TLSVerify), nullable(c.CAPEM),
		timeoutSeconds(c.Timeout), max(c.MaxConcurrency, 1), nullableInt(c.DailyTokenBudget)).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("llm: create connection: %w", err)
	}
	return id, nil
}

func (s *Store) sealSecrets(c Connection) (key, headers []byte, err error) {
	if c.APIKey == "" && len(c.Headers) == 0 {
		return nil, nil, nil
	}
	if s.cipher == nil {
		return nil, nil, ErrNoCipher
	}
	if c.APIKey != "" {
		if key, err = s.cipher.Seal([]byte(c.APIKey)); err != nil {
			return nil, nil, err
		}
	}
	if len(c.Headers) > 0 {
		raw, _ := json.Marshal(c.Headers)
		headers, err = s.cipher.Seal(raw)
	}
	return key, headers, err
}

func (s *Store) DeleteConnection(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM agent.llm_connections WHERE id = $1`, id)
	return err
}

func (s *Store) ListConnections(ctx context.Context) ([]Connection, error) {
	rows, err := s.pool.Query(ctx, CONNECTION_SELECT+` ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("llm: list connections: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Connection, error) {
		c, _, _, err := scanConnection(row)
		return c, err
	})
}

func (s *Store) Connection(ctx context.Context, id int64) (Connection, error) {
	c, key, headers, err := scanConnection(s.pool.QueryRow(ctx, CONNECTION_SELECT+` WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Connection{}, ErrNotConfigured
	}
	if err != nil {
		return Connection{}, err
	}
	return s.openSecrets(c, key, headers)
}

func (s *Store) openSecrets(c Connection, key, headers []byte) (Connection, error) {
	if len(key) == 0 && len(headers) == 0 {
		return c, nil
	}
	if s.cipher == nil {
		return Connection{}, ErrNoCipher
	}
	if len(key) > 0 {
		plain, err := s.cipher.Open(key)
		if err != nil {
			return Connection{}, err
		}
		c.APIKey = string(plain)
	}
	if len(headers) > 0 {
		plain, err := s.cipher.Open(headers)
		if err != nil {
			return Connection{}, err
		}
		_ = json.Unmarshal(plain, &c.Headers)
	}
	return c, nil
}

const CONNECTION_SELECT = `SELECT id, name, type, base_url, key_ciphertext, headers_ciphertext, extra_params,
	tls_mode, coalesce(ca_pem, ''), timeout_s, max_concurrency, coalesce(daily_token_budget, 0) FROM agent.llm_connections`

func scanConnection(row pgx.Row) (Connection, []byte, []byte, error) {
	var c Connection
	var key, headers []byte
	var timeoutS int
	err := row.Scan(&c.ID, &c.Name, &c.Type, &c.BaseURL, &key, &headers, &c.ExtraParams,
		&c.TLSMode, &c.CAPEM, &timeoutS, &c.MaxConcurrency, &c.DailyTokenBudget)
	c.Timeout = time.Duration(timeoutS) * time.Second
	return c, key, headers, err
}

func (s *Store) SaveTest(ctx context.Context, id int64, result any) error {
	_, err := s.pool.Exec(ctx, `UPDATE agent.llm_connections SET last_test = $2 WHERE id = $1`, id, result)
	return err
}

func (s *Store) SetRole(ctx context.Context, role string, connectionID int64, model string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO agent.llm_roles (role, connection_id, model) VALUES ($1, $2, $3)
		ON CONFLICT (role) DO UPDATE SET connection_id = EXCLUDED.connection_id, model = EXCLUDED.model`, role, connectionID, model)
	if err != nil {
		return fmt.Errorf("llm: set role: %w", err)
	}
	return nil
}

func (s *Store) Roles(ctx context.Context) ([]RoleBinding, error) {
	rows, err := s.pool.Query(ctx, `SELECT role, connection_id, model FROM agent.llm_roles ORDER BY role`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[RoleBinding])
}

func (s *Store) Resolve(ctx context.Context, role string) (Binding, error) {
	var b Binding
	var connID int64
	err := s.pool.QueryRow(ctx, `SELECT connection_id, model FROM agent.llm_roles WHERE role = $1`, role).Scan(&connID, &b.Model)
	if errors.Is(err, pgx.ErrNoRows) {
		return Binding{}, ErrNotConfigured
	}
	if err != nil {
		return Binding{}, err
	}
	b.Conn, err = s.Connection(ctx, connID)
	return b, err
}

func (s *Store) UsedToday(ctx context.Context, connectionID int64) (int64, error) {
	var used int64
	err := s.pool.QueryRow(ctx, `SELECT coalesce(sum(input_tokens + output_tokens), 0) FROM agent.llm_usage
		WHERE connection_id = $1 AND day = `+TODAY_UTC, connectionID).Scan(&used)
	return used, err
}

func (s *Store) Record(ctx context.Context, connectionID int64, role string, input, output int64) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO agent.llm_usage (connection_id, day, role, input_tokens, output_tokens)
		VALUES ($1, `+TODAY_UTC+`, $2, $3, $4)
		ON CONFLICT (connection_id, day, role) DO UPDATE SET
		input_tokens = agent.llm_usage.input_tokens + EXCLUDED.input_tokens,
		output_tokens = agent.llm_usage.output_tokens + EXCLUDED.output_tokens`, connectionID, role, input, output)
	return err
}

func (s *Store) Usage(ctx context.Context, day time.Time) ([]UsageRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.name, u.role, u.input_tokens, u.output_tokens, c.daily_token_budget
		FROM agent.llm_usage u JOIN agent.llm_connections c ON c.id = u.connection_id
		WHERE u.day = $1 ORDER BY c.name, u.role`, day.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[UsageRow])
}

// EventNotifier publishes gateway events, collapsing repeats so a dead provider cannot flood the log.
func EventNotifier(pool *pgxpool.Pool) Notifier {
	var mu sync.Mutex
	last := map[string]time.Time{}
	return func(ctx context.Context, eventType string, payload map[string]any) {
		key := fmt.Sprint(eventType, payload["connection_id"])
		mu.Lock()
		if time.Since(last[key]) < NOTIFY_DEDUP_WINDOW {
			mu.Unlock()
			return
		}
		last[key] = time.Now()
		mu.Unlock()
		publish(ctx, pool, eventType, payload)
	}
}

func publish(ctx context.Context, pool *pgxpool.Pool, eventType string, payload map[string]any) {
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := events.Publish(ctx, tx, events.Draft{Source: EVENT_SOURCE, Type: eventType, Severity: events.Warn, Payload: payload})
		return err
	})
	if err != nil {
		slog.Warn("llm: publish event", "type", eventType, "err", err)
	}
}

func orEmptyMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func nullable(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func nullableInt(v int64) *int64 {
	if v <= 0 {
		return nil
	}
	return &v
}

func timeoutSeconds(d time.Duration) int {
	if d <= 0 {
		return int(DEFAULT_TIMEOUT / time.Second)
	}
	return int(d / time.Second)
}
