package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/adk/session"
)

const (
	CHAT_APP      = "herdr"
	CHAT_USER     = "user"
	CHAT_CHANNEL  = "dashboard"
	MESSAGE_LIMIT = 500

	SESSION_LIST_LIMIT  = 30
	SESSION_TITLE_RUNES = 80
)

type SessionSummary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
	Messages  int       `json:"messages"`
}

type Message struct {
	ID      int64           `json:"id"`
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
	TS      time.Time       `json:"ts"`
}

// Sessions is an ADK session.Service: Postgres is the source of truth, memory is a hydrated cache.
type Sessions struct {
	session.Service
	pool *pgxpool.Pool
}

func NewSessions(pool *pgxpool.Pool) *Sessions {
	return &Sessions{Service: session.InMemoryService(), pool: pool}
}

func (s *Sessions) Create(ctx context.Context, req *session.CreateRequest) (*session.CreateResponse, error) {
	var id int64
	if err := s.pool.QueryRow(ctx, `INSERT INTO agent.sessions (channel) VALUES ($1) RETURNING id`, CHAT_CHANNEL).Scan(&id); err != nil {
		return nil, fmt.Errorf("sessions: create: %w", err)
	}
	inner := *req
	inner.SessionID = strconv.FormatInt(id, 10)
	return s.Service.Create(ctx, &inner)
}

func (s *Sessions) Get(ctx context.Context, req *session.GetRequest) (*session.GetResponse, error) {
	got, err := s.Service.Get(ctx, req)
	if !errors.Is(err, session.ErrNotFound) {
		return got, err
	}
	if err := s.hydrate(ctx, req); err != nil {
		return nil, err
	}
	return s.Service.Get(ctx, req)
}

func (s *Sessions) hydrate(ctx context.Context, req *session.GetRequest) error {
	id, err := strconv.ParseInt(req.SessionID, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: %q", session.ErrNotFound, req.SessionID)
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM agent.sessions WHERE id = $1)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%w: %q", session.ErrNotFound, req.SessionID)
	}
	created, err := s.Service.Create(ctx, &session.CreateRequest{AppName: req.AppName, UserID: req.UserID, SessionID: req.SessionID})
	if err != nil {
		return err
	}
	return s.replay(ctx, id, created.Session)
}

func (s *Sessions) replay(ctx context.Context, id int64, sess session.Session) error {
	msgs, err := s.Messages(ctx, strconv.FormatInt(id, 10))
	if err != nil {
		return err
	}
	for _, m := range msgs {
		var ev session.Event
		if err := json.Unmarshal(m.Content, &ev); err != nil {
			return fmt.Errorf("sessions: replay %d: %w", m.ID, err)
		}
		if err := s.Service.AppendEvent(ctx, sess, &ev); err != nil {
			return err
		}
	}
	return nil
}

func (s *Sessions) AppendEvent(ctx context.Context, sess session.Session, ev *session.Event) error {
	if err := s.Service.AppendEvent(ctx, sess, ev); err != nil || ev.Partial {
		return err
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO agent.messages (session_id, role, content) VALUES ($1, $2, $3)`, sess.ID(), ev.Author, raw)
	return err
}

func (s *Sessions) Messages(ctx context.Context, sessionID string) ([]Message, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, role, content, ts FROM agent.messages WHERE session_id = $1 ORDER BY id LIMIT $2`,
		sessionID, MESSAGE_LIMIT)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Message])
}

// Recent titles each session by its first user message; Postgres left() counts characters, not bytes.
func (s *Sessions) Recent(ctx context.Context, limit int) ([]SessionSummary, error) {
	if limit <= 0 {
		limit = SESSION_LIST_LIMIT
	}
	rows, err := s.pool.Query(ctx, `SELECT s.id::text,
		coalesce((SELECT left(btrim(content->'Content'->'parts'->0->>'text'), $3) FROM agent.messages
			WHERE session_id = s.id AND role = 'user' ORDER BY id LIMIT 1), ''),
		max(m.ts), count(*)::int
		FROM agent.sessions s JOIN agent.messages m ON m.session_id = s.id
		WHERE s.channel = $1 GROUP BY s.id ORDER BY max(m.ts) DESC, s.id DESC LIMIT $2`,
		CHAT_CHANNEL, min(limit, MAX_LIST_LIMIT), SESSION_TITLE_RUNES)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[SessionSummary])
}
