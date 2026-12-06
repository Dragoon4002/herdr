package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/snehendu098/herdr/internal/config"
	"github.com/snehendu098/herdr/internal/service"
	"github.com/snehendu098/herdr/internal/settings"
	"github.com/snehendu098/herdr/internal/strategy/api"
	"github.com/snehendu098/herdr/internal/strategy/backtest"
	"github.com/snehendu098/herdr/internal/strategy/monitor"
	"github.com/snehendu098/herdr/internal/strategy/notify"
	"github.com/snehendu098/herdr/internal/strategy/pysandbox"
	"github.com/snehendu098/herdr/internal/strategy/runner"
	"github.com/snehendu098/herdr/internal/strategy/schedule"
	"github.com/snehendu098/herdr/internal/strategy/strategies"
	"github.com/snehendu098/herdr/internal/strategy/upstream"
)

const (
	RESTART_DELAY     = 2 * time.Second
	REBACKTEST_WINDOW = 90 * 24 * time.Hour
)

func main() {
	if err := service.Run("strategy", register); err != nil {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}

type upstreams struct {
	market   upstream.MarketData
	executor upstream.Executor
	python   pysandbox.Runner
}

func loadUpstreams(env *config.Env) (upstreams, error) {
	up := upstreams{
		market:   upstream.NewMarketData(env.Required("MARKET_DATA_URL")),
		executor: upstream.NewExecutor(env.Required("EXECUTOR_URL")),
		python: pysandbox.Runner{
			Image:   env.String("PYSANDBOX_IMAGE", pysandbox.DEFAULT_IMAGE),
			Timeout: env.Duration("PYSANDBOX_TIMEOUT", pysandbox.DEFAULT_TIMEOUT),
		},
	}
	return up, env.Err()
}

func register(ctx context.Context, mux *http.ServeMux, deps service.Deps) error {
	up, err := loadUpstreams(deps.Env)
	if err != nil {
		return err
	}
	engine := backtest.Engine{History: up.market, Python: up.python, InitialEquity: backtest.DEFAULT_EQUITY, FeeBps: backtest.DEFAULT_FEE_BPS}
	backtests := backtest.NewService(ctx, deps.DB, engine)
	scheduler, err := startScheduler(ctx, deps, backtests)
	if err != nil {
		return err
	}
	reload := startLoops(ctx, deps, up)
	startTelegram(ctx, deps)
	api.Register(mux, api.Deps{DB: deps.DB, Catalog: up.market, Engine: engine, Backtests: backtests, Scheduler: scheduler, Reload: reload, Settings: deps.Settings})
	return nil
}

// Returns a hook that makes both loops pick up API changes immediately.
func startLoops(ctx context.Context, deps service.Deps, up upstreams) func(context.Context) {
	watcher := monitor.NewWatcher(deps.DB)
	strategyRunner := runner.New(runner.Deps{DB: deps.DB, History: up.market, Python: up.python, Executor: up.executor, Tokens: up.market})
	go supervise(ctx, "monitors", func(ctx context.Context) error { return watcher.Run(ctx, deps.Redis) })
	go supervise(ctx, "runner", func(ctx context.Context) error { return strategyRunner.Run(ctx, deps.Redis) })
	return func(ctx context.Context) {
		_ = watcher.Reload(ctx)
		_ = strategyRunner.Reload(ctx)
	}
}

func startScheduler(ctx context.Context, deps service.Deps, backtests *backtest.Service) (*schedule.Scheduler, error) {
	scheduler := schedule.New(deps.DB, map[string]schedule.Hook{
		schedule.WeeklyRebacktest: func(ctx context.Context) error { return rebacktest(ctx, deps, backtests) },
	})
	if err := scheduler.Start(ctx); err != nil {
		return nil, err
	}
	go func() {
		<-ctx.Done()
		scheduler.Stop()
	}()
	return scheduler, nil
}

func rebacktest(ctx context.Context, deps service.Deps, backtests *backtest.Service) error {
	active, err := strategies.Store{DB: deps.DB}.Active(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, rec := range active {
		if _, err := backtests.Start(ctx, rec.Strategy, now.Add(-REBACKTEST_WINDOW), now); err != nil {
			return err
		}
	}
	return nil
}

// Loops die on Redis errors; restarting keeps the watchdog alive across Redis blips.
func supervise(ctx context.Context, name string, loop func(context.Context) error) {
	for ctx.Err() == nil {
		if err := loop(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("loop stopped, restarting", "loop", name, "err", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(RESTART_DELAY):
		}
	}
}

func startTelegram(ctx context.Context, deps service.Deps) {
	tg := notify.Telegram{Config: telegramConfig(deps.Settings), BaseURL: notify.DEFAULT_BASE_URL}
	go supervise(ctx, "telegram", func(ctx context.Context) error { return tg.Run(ctx, deps.DB) })
}

func telegramConfig(store *settings.Store) notify.ConfigFunc {
	return func(ctx context.Context) (string, string, error) {
		token, err := store.SecretOr(ctx, settings.TELEGRAM_TOKEN_KEY, "TELEGRAM_BOT_TOKEN")
		if err != nil {
			return "", "", err
		}
		chat, err := store.SecretOr(ctx, settings.TELEGRAM_CHAT_KEY, "TELEGRAM_CHAT_ID")
		return token.Value, chat.Value, err
	}
}
