package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/snehendu098/herdr/internal/config"
	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/settings"
	"github.com/snehendu098/herdr/internal/vault"
)

const (
	SHUTDOWN_GRACE         = 10 * time.Second
	DEFAULT_MCP_TOKEN_FILE = "/run/herdr/mcp.token"
)

// MCPToken is shared by executor and orchestrator; compose keygen writes it next to the master key.
func MCPToken(env *config.Env) string {
	if token := env.String("EXECUTOR_MCP_TOKEN", ""); token != "" {
		return token
	}
	raw, err := os.ReadFile(env.String("HERDR_MCP_TOKEN_FILE", DEFAULT_MCP_TOKEN_FILE))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

type Deps struct {
	Env      *config.Env
	DB       *pgxpool.Pool
	Redis    *redis.Client
	Settings *settings.Store
}

type Register func(ctx context.Context, mux *http.ServeMux, deps Deps) error

// Run blocks until SIGINT/SIGTERM, then drains in-flight requests.
func Run(name string, register Register) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	deps, addr, err := connect(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	defer deps.DB.Close()
	defer deps.Redis.Close()
	mux := http.NewServeMux()
	mux.Handle("GET /health", HealthHandler(name, map[string]Check{
		"postgres": deps.DB.Ping,
		"redis":    func(ctx context.Context) error { return deps.Redis.Ping(ctx).Err() },
	}))
	if err := register(ctx, mux, deps); err != nil {
		return fmt.Errorf("%s: register: %w", name, err)
	}
	return serve(ctx, name, addr, mux)
}

func connect(ctx context.Context) (Deps, string, error) {
	env := config.FromOS()
	dbURL, redisURL := env.Required("DATABASE_URL"), env.Required("REDIS_URL")
	addr := ":" + env.Required("PORT")
	if err := env.Err(); err != nil {
		return Deps{}, "", err
	}
	keys, err := vault.Load(env.String("HERDR_KEY_FILE", vault.DEFAULT_KEY_PATH))
	if err != nil {
		return Deps{}, "", err
	}
	pool, err := openDB(ctx, dbURL)
	if err != nil {
		return Deps{}, "", err
	}
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		pool.Close()
		return Deps{}, "", fmt.Errorf("redis url: %w", err)
	}
	store := &settings.Store{Pool: pool, Vault: keys, Env: env}
	return Deps{Env: env, DB: pool, Redis: redis.NewClient(opts), Settings: store}, addr, nil
}

func openDB(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := db.Connect(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func serve(ctx context.Context, name, addr string, mux *http.ServeMux) error {
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	errs := make(chan error, 1)
	go func() { errs <- srv.ListenAndServe() }()
	slog.Info("service started", "service", name, "addr", addr)
	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), SHUTDOWN_GRACE)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
