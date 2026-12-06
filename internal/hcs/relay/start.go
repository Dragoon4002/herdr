package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/hcs"
	"github.com/snehendu098/herdr/internal/service"
)

const (
	DEFAULT_EXECUTOR_URL = "http://executor:8084"
	RESTART_DELAY        = 5 * time.Second
	FUND_TIMEOUT         = 10 * time.Second
)

// Start runs the relay in the background; a missing operator key degrades to a logged no-op.
func Start(ctx context.Context, deps service.Deps) {
	client, err := hcs.New(ctx, hcs.ConfigFromEnv(deps.Env))
	if err != nil {
		slog.Warn("hcs relay: operator unavailable, publishing disabled", "err", err)
		client, _ = hcs.New(ctx, hcs.Config{})
	}
	r := &Relay{HCS: client, ActiveFund: ExecutorFund(deps.Env.String("EXECUTOR_URL", DEFAULT_EXECUTOR_URL)), Decision: StoredDecision(deps.DB)}
	go r.run(ctx, deps.DB)
}

func (r *Relay) run(ctx context.Context, pool *pgxpool.Pool) {
	if err := startAtHead(ctx, pool); err != nil {
		slog.Warn("hcs relay: cursor init", "err", err)
	}
	for ctx.Err() == nil {
		if err := events.Consume(ctx, pool, CONSUMER, []string{events.CommitteeProgress}, r.Handle); err != nil && ctx.Err() == nil {
			slog.Warn("hcs relay stopped, restarting", "err", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(RESTART_DELAY):
		}
	}
}

// startAtHead keeps a first boot from replaying every historic verdict onto a brand-new fund topic.
func startAtHead(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `INSERT INTO shared.consumer_cursors (consumer, last_event_id)
		SELECT $1, coalesce(max(id), 0) FROM shared.events ON CONFLICT (consumer) DO NOTHING`, CONSUMER)
	return err
}

func StoredDecision(pool *pgxpool.Pool) func(context.Context, int64) (Decision, error) {
	return func(ctx context.Context, id int64) (Decision, error) {
		var d Decision
		err := pool.QueryRow(ctx, `SELECT id, asset, coalesce(verdict, ''), coalesce(reports, 'null'), coalesce(debate, 'null'), created_at
			FROM agent.decisions WHERE id = $1`, id).Scan(&d.ID, &d.Asset, &d.Verdict, &d.Reports, &d.Debate, &d.CreatedAt)
		if err != nil {
			return Decision{}, fmt.Errorf("hcs relay: decision %d: %w", id, err)
		}
		return d, nil
	}
}

// ExecutorFund reads GET {executor}/fund; 404 means no fund is live, so verdicts are skipped.
func ExecutorFund(baseURL string) func(context.Context) (Fund, error) {
	client := &http.Client{Timeout: FUND_TIMEOUT}
	target := strings.TrimRight(baseURL, "/") + "/fund"
	return func(ctx context.Context) (Fund, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return Fund{}, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return Fund{}, fmt.Errorf("hcs relay: executor fund: %w", err)
		}
		defer resp.Body.Close()
		return decodeFund(resp)
	}
}

func decodeFund(resp *http.Response) (Fund, error) {
	switch resp.StatusCode {
	case http.StatusOK:
		var f Fund
		err := json.NewDecoder(resp.Body).Decode(&f)
		return f, err
	case http.StatusNotFound:
		return Fund{}, nil
	}
	return Fund{}, fmt.Errorf("hcs relay: executor fund: status %d", resp.StatusCode)
}
