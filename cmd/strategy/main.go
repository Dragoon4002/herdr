package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/snehendu098/herdr/internal/service"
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

func register(ctx context.Context, mux *http.ServeMux, deps service.Deps) error {
	env := deps.Env
	market := upstream.NewMarketData(env.Required("MARKET_DATA_URL"))
	executor := upstream.NewExecutor(env.Required("EXECUTOR_URL"))
	python := pysandbox.Runner{
		Image:   env.String("PYSANDBOX_IMAGE", pysandbox.DEFAULT_IMAGE),
		Timeout: env.Duration("PYSANDBOX_TIMEOUT", pysandbox.DEFAULT_TIMEOUT),
	}
	if err := env.Err(); err != nil {
		return err
	}
	engine := backtest.Engine{History: market, Python: python, InitialEquity: backtest.DEFAULT_EQUITY, FeeBps: backtest.DEFAULT_FEE_BPS}
	backtests := backtest.NewService(ctx, deps.DB, engine)
	watcher := monitor.NewWatcher(deps.DB)
	strategyRunner := runner.New(runner.Deps{DB: deps.DB, History: market, Python: python, Executor: executor, Tokens: market})
	scheduler, err := startScheduler(ctx, deps, backtests)
	if err != nil {
		return err
	}
	go supervise(ctx, "monitors", func(ctx context.Context) error { return watcher.Run(ctx, deps.Redis) })
	go supervise(ctx, "runner", func(ctx context.Context) error { return strategyRunner.Run(ctx, deps.Redis) })
	startTelegram(ctx, deps)
	api.Register(mux, api.Deps{
		DB: deps.DB, Catalog: market, Engine: engine, Backtests: backtests, Scheduler: scheduler,
		Reload: func(ctx context.Context) {
			_ = watcher.Reload(ctx)
			_ = strategyRunner.Reload(ctx)
		},
	})
	return nil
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
	token, chatID := deps.Env.String("TELEGRAM_BOT_TOKEN", ""), deps.Env.String("TELEGRAM_CHAT_ID", "")
	if token == "" || chatID == "" {
		return
	}
	tg := notify.Telegram{Token: token, ChatID: chatID, BaseURL: notify.DEFAULT_BASE_URL}
	go supervise(ctx, "telegram", func(ctx context.Context) error { return tg.Run(ctx, deps.DB) })
}
