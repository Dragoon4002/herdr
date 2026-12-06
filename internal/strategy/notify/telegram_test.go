package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/snehendu098/herdr/internal/events"
)

func TestShouldNotify(t *testing.T) {
	cases := map[string]events.Event{
		"warn":           {Type: events.OrderFailed, Severity: events.Warn},
		"monitor fired":  {Type: events.MonitorFired, Severity: events.Info},
		"approval":       {Type: events.ApprovalPending, Severity: events.Info},
		"strategy sig":   {Type: events.StrategySignal, Severity: events.Info},
		"critical depth": {Type: events.RiskBreach, Severity: events.Critical, Depth: 2},
	}
	for name, e := range cases {
		if !shouldNotify(e) {
			t.Fatalf("%s: want notify", name)
		}
	}
	if shouldNotify(events.Event{Type: events.OrderFilled, Severity: events.Info}) {
		t.Fatal("info fill should be quiet")
	}
}

func TestSendPostsToBotAPI(t *testing.T) {
	var got struct {
		ChatID string `json:"chat_id"`
		Text   string `json:"text"`
	}
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	tg := Telegram{Config: fixed("T0K", "42"), BaseURL: srv.URL}
	e := events.Event{ID: 9, Type: events.MonitorFired, Severity: events.Warn, Payload: json.RawMessage(`{"asset":"HBAR"}`)}
	if err := tg.Handle(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if path != "/botT0K/sendMessage" || got.ChatID != "42" || !strings.Contains(got.Text, "monitor.fired") || !strings.Contains(got.Text, "HBAR") {
		t.Fatalf("path %s got %+v", path, got)
	}
}

func TestSendSurfacesHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	tg := Telegram{Config: fixed("x", "1"), BaseURL: srv.URL}
	if err := tg.Handle(context.Background(), events.Event{Type: events.RiskBreach, Severity: events.Critical}); err == nil {
		t.Fatal("want error")
	}
}

func fixed(token, chatID string) ConfigFunc {
	return func(context.Context) (string, string, error) { return token, chatID, nil }
}

func TestUnconfiguredSkipsSend(t *testing.T) {
	tg := Telegram{Config: fixed("", ""), BaseURL: "http://127.0.0.1:1"}
	if err := tg.Handle(context.Background(), events.Event{Type: events.RiskBreach, Severity: events.Critical}); err != nil {
		t.Fatalf("unconfigured must be a no-op, got %v", err)
	}
}
