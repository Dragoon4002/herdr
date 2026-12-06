package marketdata

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/snehendu098/herdr/internal/events"
)

const (
	DEFAULT_MAX_STREAMS = 32
	DEFAULT_PING_EVERY  = 15 * time.Second
	SUBSCRIBER_BUFFER   = 64
)

var streamPrefixes = []string{"tick", "book", "funding"}

func (a *API) acquireStream(w http.ResponseWriter) bool {
	if a.openStreams.Add(1) > int32(cmp.Or(a.MaxStreams, DEFAULT_MAX_STREAMS)) {
		a.openStreams.Add(-1)
		writeError(w, http.StatusServiceUnavailable, "too_many_streams", "stream limit reached, retry later")
		return false
	}
	return true
}

func (a *API) releaseStream() { a.openStreams.Add(-1) }

func (a *API) stream(w http.ResponseWriter, r *http.Request) {
	patterns := splitList(r.URL.Query().Get("channels"))
	if len(patterns) == 0 || slices.ContainsFunc(patterns, notStreamChannel) {
		writeError(w, http.StatusBadRequest, "bad_channels", "channels must be tick.*, book.* or funding.* patterns")
		return
	}
	if !a.acquireStream(w) {
		return
	}
	defer a.releaseStream()
	sub := a.Redis.PSubscribe(r.Context(), patterns...)
	defer sub.Close()
	relay(w, r, a.pingEvery(), sub.Channel(), func(msg *redis.Message) (string, []byte, bool) {
		kind, _, _ := strings.Cut(msg.Channel, ".")
		return kind, []byte(msg.Payload), true
	})
}

// Pings keep proxies from closing idle streams and surface dead clients on the next write.
func relay[T any](w http.ResponseWriter, r *http.Request, ping time.Duration, feed <-chan T, toEvent func(T) (string, []byte, bool)) {
	startSSE(w)
	ticker := time.NewTicker(ping)
	defer ticker.Stop()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			err = writeComment(w, "ping")
		case item := <-feed:
			if name, data, ok := toEvent(item); ok {
				err = writeEvent(w, name, data)
			}
		}
		if err != nil {
			return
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

func writeComment(w http.ResponseWriter, text string) error {
	if _, err := fmt.Fprintf(w, ": %s\n\n", text); err != nil {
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

func (a *API) eventStream(w http.ResponseWriter, r *http.Request) {
	if !a.acquireStream(w) {
		return
	}
	defer a.releaseStream()
	types := splitList(r.URL.Query().Get("types"))
	feed, unsubscribe := a.Events.Subscribe()
	defer unsubscribe()
	relay(w, r, a.pingEvery(), feed, func(e events.Event) (string, []byte, bool) {
		if len(types) > 0 && !slices.Contains(types, e.Type) {
			return "", nil, false
		}
		e.TS = e.TS.UTC()
		body, _ := json.Marshal(eventJSON(e))
		return e.Type, body, true
	})
}

func (a *API) pingEvery() time.Duration { return cmp.Or(a.PingEvery, DEFAULT_PING_EVERY) }

// EventHub holds the single LISTEN connection and fans events out to every SSE client.
type EventHub struct {
	DB       *pgxpool.Pool
	Consumer string
	mu       sync.Mutex
	subs     map[chan events.Event]struct{}
}

func (h *EventHub) Run(ctx context.Context) error {
	if err := parkCursorAtHead(ctx, h.DB, h.Consumer); err != nil {
		return err
	}
	return events.Consume(ctx, h.DB, h.Consumer, nil, h.broadcast)
}

func (h *EventHub) Subscribe() (<-chan events.Event, func()) {
	feed := make(chan events.Event, SUBSCRIBER_BUFFER)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs == nil {
		h.subs = map[chan events.Event]struct{}{}
	}
	h.subs[feed] = struct{}{}
	return feed, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs, feed)
	}
}

// A slow client loses events rather than stalling every other client.
func (h *EventHub) broadcast(_ context.Context, e events.Event) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for feed := range h.subs {
		select {
		case feed <- e:
		default:
		}
	}
	return nil
}

// Browsers only want live events, so the hub skips whatever happened while it was down.
func parkCursorAtHead(ctx context.Context, pool *pgxpool.Pool, consumer string) error {
	_, err := pool.Exec(ctx, `INSERT INTO shared.consumer_cursors (consumer, last_event_id)
		VALUES ($1, COALESCE((SELECT max(id) FROM shared.events), 0))
		ON CONFLICT (consumer) DO UPDATE SET last_event_id = EXCLUDED.last_event_id`, consumer)
	return err
}
