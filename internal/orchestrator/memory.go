package orchestrator

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	RECENT_DECISIONS = 5
	RECENT_LESSONS   = 3
)

type Embedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

type PastDecision struct {
	ID        int64
	Verdict   *string
	CreatedAt time.Time
	Horizon   *string
	Return    *string
}

// Memory serves decision history (SQL), lessons (pgvector or full-text) and the user profile.
type Memory struct {
	pool  *pgxpool.Pool
	embed Embedder
}

func NewMemory(pool *pgxpool.Pool, embed Embedder) *Memory { return &Memory{pool: pool, embed: embed} }

func (m *Memory) RecentDecisions(ctx context.Context, asset string, limit int) ([]PastDecision, error) {
	rows, err := m.pool.Query(ctx, `SELECT d.id, d.verdict, d.created_at, o.horizon::text, o.realized_return::text
		FROM agent.decisions d LEFT JOIN agent.outcomes o ON o.decision_id = d.id
		WHERE d.asset = $1 ORDER BY d.id DESC LIMIT $2`, asset, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PastDecision])
}

func (m *Memory) SaveLesson(ctx context.Context, decisionID *int64, text, asset, regime string) error {
	vec := m.vector(ctx, text)
	_, err := m.pool.Exec(ctx, `INSERT INTO agent.lessons (decision_id, text, asset, regime, embedding)
		VALUES ($1, $2, $3, $4, $5::vector)`, decisionID, text, nullString(asset), nullString(regime), vec)
	return err
}

func (m *Memory) Lessons(ctx context.Context, query, asset string, limit int) ([]string, error) {
	if vec := m.vector(ctx, query); vec != nil {
		return m.collectText(ctx, `SELECT text FROM agent.lessons WHERE embedding IS NOT NULL AND ($2 = '' OR asset = $2)
			ORDER BY embedding <-> $1::vector LIMIT $3`, *vec, asset, limit)
	}
	return m.collectText(ctx, `SELECT text FROM agent.lessons WHERE tsv @@ plainto_tsquery('english', $1) AND ($2 = '' OR asset = $2)
		ORDER BY ts_rank(tsv, plainto_tsquery('english', $1)) DESC LIMIT $3`, query, asset, limit)
}

func (m *Memory) collectText(ctx context.Context, sql string, args ...any) ([]string, error) {
	rows, err := m.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// vector returns nil when no embedder is configured or it fails, which selects the full-text path.
func (m *Memory) vector(ctx context.Context, text string) *string {
	if m.embed == nil {
		return nil
	}
	vec, err := m.embed.Embed(ctx, text)
	if err != nil {
		slog.Warn("memory: embed failed, using full-text", "err", err)
		return nil
	}
	parts := make([]string, len(vec))
	for i, v := range vec {
		parts[i] = strconv.FormatFloat(float64(v), 'g', -1, 32)
	}
	literal := "[" + strings.Join(parts, ",") + "]"
	return &literal
}

func (m *Memory) DecisionContext(ctx context.Context, asset string) string {
	var b strings.Builder
	past, _ := m.RecentDecisions(ctx, asset, RECENT_DECISIONS)
	for _, d := range past {
		fmt.Fprintf(&b, "- #%d %s %s", d.ID, d.CreatedAt.Format(time.DateOnly), deref(d.Verdict))
		if d.Return != nil {
			fmt.Fprintf(&b, " → return %s over %s", *d.Return, deref(d.Horizon))
		}
		b.WriteString("\n")
	}
	lessons, _ := m.Lessons(ctx, asset, asset, RECENT_LESSONS)
	for _, l := range lessons {
		fmt.Fprintf(&b, "- lesson: %s\n", l)
	}
	return b.String()
}

func (m *Memory) Profile(ctx context.Context) string {
	rows, err := m.pool.Query(ctx, `SELECT key || ': ' || value::text FROM agent.user_profile WHERE key <> $1 ORDER BY key`, FORECAST_SETTINGS_KEY)
	if err != nil {
		return ""
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return ""
	}
	return strings.Join(lines, "\n")
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
