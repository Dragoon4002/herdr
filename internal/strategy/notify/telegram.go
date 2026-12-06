package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
)

const (
	DEFAULT_BASE_URL = "https://api.telegram.org"
	CONSUMER         = "strategy-telegram"
	SEND_TIMEOUT     = 10 * time.Second
)

var alwaysNotify = []string{events.MonitorFired, events.StrategySignal, events.ApprovalPending, events.ApprovalTimeout}

// Read per alert so a token saved in settings applies without a restart.
type ConfigFunc func(ctx context.Context) (token, chatID string, err error)

type Telegram struct {
	Config  ConfigFunc
	BaseURL string
}

func shouldNotify(e events.Event) bool {
	return e.Severity == events.Warn || e.Severity == events.Critical || slices.Contains(alwaysNotify, e.Type)
}

// A fresh consumer starts at the newest event so a first boot does not replay the whole log.
func (t Telegram) Run(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `INSERT INTO shared.consumer_cursors (consumer, last_event_id)
		SELECT $1, coalesce(max(id), 0) FROM shared.events ON CONFLICT (consumer) DO NOTHING`, CONSUMER)
	if err != nil {
		return fmt.Errorf("telegram: cursor: %w", err)
	}
	return events.Consume(ctx, pool, CONSUMER, nil, t.handleBestEffort)
}

// Alerts are best effort: a dead bot token must not stall the cursor forever.
func (t Telegram) handleBestEffort(ctx context.Context, e events.Event) error {
	if err := t.Handle(ctx, e); err != nil {
		slog.Warn("telegram: alert dropped", "event", e.ID, "err", err)
	}
	return nil
}

func (t Telegram) Handle(ctx context.Context, e events.Event) error {
	if !shouldNotify(e) {
		return nil
	}
	token, chatID, err := t.Config(ctx)
	if err != nil || token == "" || chatID == "" {
		return err
	}
	return t.send(ctx, token, chatID, fmt.Sprintf("[%s] %s #%d\n%s", e.Severity, e.Type, e.ID, e.Payload))
}

func (t Telegram) send(ctx context.Context, token, chatID, text string) error {
	body, _ := json.Marshal(map[string]string{"chat_id": chatID, "text": text})
	ctx, cancel := context.WithTimeout(ctx, SEND_TIMEOUT)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.BaseURL+"/bot"+token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		// url.Error embeds the request URL, which contains the bot token.
		err = urlErr.Err
	}
	if err != nil {
		return fmt.Errorf("telegram: send: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("telegram: send: status %d", resp.StatusCode)
	}
	return nil
}
