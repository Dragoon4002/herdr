package marketdata

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
)

const CURSOR_CLEANUP_TIMEOUT = 5 * time.Second

var streamPrefixes = []string{"tick", "book", "funding"}

func (a *API) stream(w http.ResponseWriter, r *http.Request) {
	patterns := splitList(r.URL.Query().Get("channels"))
	if len(patterns) == 0 || slices.ContainsFunc(patterns, notStreamChannel) {
		writeError(w, http.StatusBadRequest, "bad_channels", "channels must be tick.*, book.* or funding.* patterns")
		return
	}
	sub := a.Redis.PSubscribe(r.Context(), patterns...)
	defer sub.Close()
	startSSE(w)
	messages := sub.Channel()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-messages:
			kind, _, _ := strings.Cut(msg.Channel, ".")
			if writeEvent(w, kind, []byte(msg.Payload)) != nil {
				return
			}
		}
	}
}

func isStreamChannel(pattern string) bool {
	kind, _, ok := strings.Cut(pattern, ".")
	return ok && slices.Contains(streamPrefixes, kind)
}

func notStreamChannel(pattern string) bool { return !isStreamChannel(pattern) }

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func startSSE(w http.ResponseWriter) {
	w.Header().Set("content-type", "text/event-stream")
	w.Header().Set("cache-control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(w).Flush()
}

func writeEvent(w http.ResponseWriter, name string, data []byte) error {
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
		return err
	}
	return http.NewResponseController(w).Flush()
}

type eventJSON struct {
	ID       int64           `json:"id"`
	TS       time.Time       `json:"ts"`
	Source   string          `json:"source"`
	Type     string          `json:"type"`
	Severity string          `json:"severity"`
	Payload  json.RawMessage `json:"payload"`
	CauseID  *int64          `json:"cause_id"`
	Depth    int             `json:"depth"`
}

// Each connection gets a throwaway cursor parked at the head, so browsers see only live events.
func (a *API) eventStream(w http.ResponseWriter, r *http.Request) {
	consumer := "sse:" + rand.Text()
	if err := parkCursorAtHead(r.Context(), a.DB, consumer); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	defer dropCursor(a.DB, consumer)
	startSSE(w)
	err := events.Consume(r.Context(), a.DB, consumer, splitList(r.URL.Query().Get("types")), func(_ context.Context, e events.Event) error {
		body, _ := json.Marshal(eventJSON(e))
		return writeEvent(w, e.Type, body)
	})
	if err != nil && r.Context().Err() == nil {
		slog.Warn("marketdata: event stream ended", "err", err)
	}
}

func parkCursorAtHead(ctx context.Context, pool *pgxpool.Pool, consumer string) error {
	_, err := pool.Exec(ctx, `INSERT INTO shared.consumer_cursors (consumer, last_event_id)
		VALUES ($1, COALESCE((SELECT max(id) FROM shared.events), 0))`, consumer)
	return err
}

func dropCursor(pool *pgxpool.Pool, consumer string) {
	ctx, cancel := context.WithTimeout(context.Background(), CURSOR_CLEANUP_TIMEOUT)
	defer cancel()
	_, _ = pool.Exec(ctx, `DELETE FROM shared.consumer_cursors WHERE consumer = $1`, consumer)
}
