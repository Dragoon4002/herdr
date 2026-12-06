package marketdata

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/redisx/redistest"
)

const sseTimeout = 15 * time.Second

func openStream(t *testing.T, ctx context.Context, url string) <-chan string {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("content-type") != "text/event-stream" {
		t.Fatalf("status %d %s", resp.StatusCode, resp.Header.Get("content-type"))
	}
	lines := make(chan string, 64)
	go func() {
		defer resp.Body.Close()
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()
	return lines
}

func waitForLine(t *testing.T, ctx context.Context, lines <-chan string, retry func(), want string) string {
	t.Helper()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case line := <-lines:
			if strings.Contains(line, want) {
				return line
			}
		case <-ticker.C:
			retry()
		case <-ctx.Done():
			t.Fatalf("never saw %q", want)
		}
	}
}

func TestStreamRelaysRedisChannels(t *testing.T) {
	rdb := redistest.Start(t)
	srv := httptest.NewServer(newMux(&API{Redis: rdb}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), sseTimeout)
	defer cancel()
	lines := openStream(t, ctx, srv.URL+"/stream?channels=tick.*.HBAR")
	publish := func() {
		_ = redisx.PublishTick(ctx, rdb, redisx.Tick{Asset: "BTC", Venue: VenueBinance, Px: "1", TS: time.Now()})
		_ = redisx.PublishTick(ctx, rdb, redisx.Tick{Asset: "HBAR", Venue: VenueBinance, Px: "0.05", TS: time.Now()})
	}
	waitForLine(t, ctx, lines, publish, "event: tick")
	data := <-lines
	if !strings.HasPrefix(data, "data: ") || !strings.Contains(data, `"asset":"HBAR"`) {
		t.Fatalf("data %q", data)
	}
}

func TestStreamRejectsUnknownChannels(t *testing.T) {
	var body errorBody
	code := getBody(t, newMux(&API{}), "/stream?channels=px:*", &body)
	if code != http.StatusBadRequest || body.Error.Code != "bad_channels" {
		t.Fatalf("%d %+v", code, body)
	}
}

func TestEventStreamRelaysOnlyNewEvents(t *testing.T) {
	pool := setupDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), sseTimeout)
	defer cancel()
	publish := func(eventType string) {
		_ = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			_, err := events.Publish(ctx, tx, events.Draft{Source: "test", Type: eventType})
			return err
		})
	}
	publish(events.OrderFilled)
	hub := &EventHub{DB: pool, Consumer: "sse-test"}
	go func() { _ = hub.Run(ctx) }()
	srv := httptest.NewServer(newMux(&API{Events: hub}))
	t.Cleanup(srv.Close)
	lines := openStream(t, ctx, srv.URL+"/events/stream?types="+events.DataStale)
	other := openStream(t, ctx, srv.URL+"/events/stream")
	line := waitForLine(t, ctx, lines, func() { publish(events.DataStale) }, "event: ")
	if line != "event: "+events.DataStale {
		t.Fatalf("first event %q", line)
	}
	if data := <-lines; !strings.Contains(data, `"type":"data.stale"`) || !strings.Contains(data, `"depth":0`) {
		t.Fatalf("data %q", data)
	}
	waitForLine(t, ctx, other, func() {}, "event: "+events.DataStale)
	var listeners int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE query ILIKE 'LISTEN%'`).Scan(&listeners)
	if listeners != 1 {
		t.Fatalf("%d LISTEN connections for 2 clients, want 1 shared", listeners)
	}
}

func TestStreamsAreCappedAndPinged(t *testing.T) {
	rdb := redistest.Start(t)
	srv := httptest.NewServer(newMux(&API{Redis: rdb, MaxStreams: 1, PingEvery: 50 * time.Millisecond}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), sseTimeout)
	defer cancel()
	lines := openStream(t, ctx, srv.URL+"/stream?channels=tick.*.HBAR")
	waitForLine(t, ctx, lines, func() {}, ": ping")
	resp, err := http.Get(srv.URL + "/stream?channels=tick.*.BTC")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("second stream status %d want 503", resp.StatusCode)
	}
}
