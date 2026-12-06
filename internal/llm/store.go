package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
)

const (
	EVENT_SOURCE        = "orchestrator"
	NOTIFY_DEDUP_WINDOW = 10 * time.Minute
	TODAY_UTC           = `(now() AT TIME ZONE 'utc')::date`
)

const SECRET_PREFIX = "llm_conn:"

// Secrets is the machine vault (settings.Store): API keys and headers never touch agent.* tables.
type Secrets interface {
	SetSecret(ctx context.Context, name, value string) error
	Secret(ctx context.Context, name string) (string, bool, error)
}

type Store struct {
	pool    *pgxpool.Pool
	secrets Secrets
}

type connSecret struct {
	APIKey  string            `json:"api_key,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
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

func NewStore(pool *pgxpool.Pool, secrets Secrets) *Store {
	return &Store{pool: pool, secrets: secrets}
}

func (s *Store) CreateConnection(ctx context.Context, c Connection) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO agent.llm_connections
		(name, type, base_url, extra_params, tls_mode, ca_pem, timeout_s, max_concurrency, daily_token_budget, unlimited)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		c.Name, c.Type, c.BaseURL, orEmptyMap(c.ExtraParams), orDefault(c.TLSMode, TLSVerify), nullable(c.CAPEM),
		timeoutSeconds(c.Timeout), max(c.MaxConcurrency, 1), nullableInt(c.DailyTokenBudget), c.Unlimited).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("llm: create connection: %w", err)
	}
	if err := s.saveSecret(ctx, id, c); err != nil {
		_ = s.DeleteConnection(ctx, id)
		return 0, err
	}
	return id, nil
}

func (s *Store) saveSecret(ctx context.Context, id int64, c Connection) error {
	if c.APIKey == "" && len(c.Headers) == 0 {
		return nil
	}
	raw, _ := json.Marshal(connSecret{APIKey: c.APIKey, Headers: c.Headers})
	if err := s.secrets.SetSecret(ctx, secretName(id), string(raw)); err != nil {
		return fmt.Errorf("llm: store connection secret: %w", err)
	}
	return nil
}

func secretName(id int64) string { return SECRET_PREFIX + strconv.FormatInt(id, 10) }

func (s *Store) DeleteConnection(ctx context.Context, id int64) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM shared.secrets WHERE name = $1`, secretName(id)); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM agent.llm_connections WHERE id = $1`, id)
	return err
}

func (s *Store) ListConnections(ctx context.Context) ([]Connection, error) {
	rows, err := s.pool.Query(ctx, CONNECTION_SELECT+` ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("llm: list connections: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Connection, error) {
		return scanConnection(row)
	})
	if err != nil {
		return nil, err
	}
	for i := range list {
		sec, err := s.secret(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].HasKey = sec.APIKey != ""
	}
	return list, nil
}

func (s *Store) Connection(ctx context.Context, id int64) (Connection, error) {
	c, err := scanConnection(s.pool.QueryRow(ctx, CONNECTION_SELECT+` WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Connection{}, ErrNotConfigured
	}
	if err != nil {
		return Connection{}, err
	}
	sec, err := s.secret(ctx, id)
	if err != nil {
		return Connection{}, err
	}
	c.APIKey, c.Headers, c.HasKey = sec.APIKey, sec.Headers, sec.APIKey != ""
	return c, nil
}

func (s *Store) secret(ctx context.Context, id int64) (connSecret, error) {
	var sec connSecret
	raw, ok, err := s.secrets.Secret(ctx, secretName(id))
	if err != nil || !ok {
		return sec, err
	}
	if err := json.Unmarshal([]byte(raw), &sec); err != nil {
		return sec, fmt.Errorf("llm: connection %d secret: %w", id, err)
	}
	return sec, nil
}

const CONNECTION_SELECT = `SELECT id, name, type, base_url, extra_params,
	tls_mode, coalesce(ca_pem, ''), timeout_s, max_concurrency, coalesce(daily_token_budget, 0), unlimited FROM agent.llm_connections`

func scanConnection(row pgx.Row) (Connection, error) {
	var c Connection
	var timeoutS int
	err := row.Scan(&c.ID, &c.Name, &c.Type, &c.BaseURL, &c.ExtraParams,
		&c.TLSMode, &c.CAPEM, &timeoutS, &c.MaxConcurrency, &c.DailyTokenBudget, &c.Unlimited)
	c.Timeout = time.Duration(timeoutS) * time.Second
	return c, err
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

// Reserve locks the connection row so concurrent check-and-book is serialized; budget <= 0 is unlimited.
func (s *Store) Reserve(ctx context.Context, connectionID int64, role string, estimate, budget int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM agent.llm_connections WHERE id = $1 FOR UPDATE`, connectionID); err != nil {
			return err
		}
		var used int64
		err := tx.QueryRow(ctx, `SELECT coalesce(sum(input_tokens + output_tokens), 0) FROM agent.llm_usage
			WHERE connection_id = $1 AND day = `+TODAY_UTC, connectionID).Scan(&used)
		if err != nil {
			return err
		}
		if budget > 0 && used+estimate > budget {
			return ErrBudgetExhausted
		}
		return addUsage(ctx, tx, connectionID, role, estimate, 0)
	})
}

// Settle swaps the booked estimate for real usage. ponytail: a call spanning UTC midnight settles into the new day.
func (s *Store) Settle(ctx context.Context, connectionID int64, role string, estimate, input, output int64) error {
	return addUsage(ctx, s.pool, connectionID, role, input-estimate, output)
}

func addUsage(ctx context.Context, db interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, connectionID int64, role string, input, output int64) error {
	_, err := db.Exec(ctx, `INSERT INTO agent.llm_usage (connection_id, day, role, input_tokens, output_tokens)
		VALUES ($1, `+TODAY_UTC+`, $2, greatest($3, 0), $4)
		ON CONFLICT (connection_id, day, role) DO UPDATE SET
		input_tokens = greatest(agent.llm_usage.input_tokens + $3, 0),
		output_tokens = agent.llm_usage.output_tokens + EXCLUDED.output_tokens`, connectionID, role, input, output)
	return err
}

func (s *Store) Usage(ctx context.Context, day time.Time) ([]UsageRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.name, u.role, u.input_tokens, u.output_tokens,
		CASE WHEN c.unlimited THEN NULL ELSE coalesce(c.daily_token_budget, $2) END
		FROM agent.llm_usage u JOIN agent.llm_connections c ON c.id = u.connection_id
		WHERE u.day = $1 ORDER BY c.name, u.role`, day.Format(time.DateOnly), DEFAULT_DAILY_BUDGET)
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
