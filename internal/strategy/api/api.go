package api

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/settings"
	"github.com/snehendu098/herdr/internal/strategy/backtest"
	"github.com/snehendu098/herdr/internal/strategy/monitor"
	"github.com/snehendu098/herdr/internal/strategy/schedule"
	"github.com/snehendu098/herdr/internal/strategy/spec"
	"github.com/snehendu098/herdr/internal/strategy/strategies"
)

type Deps struct {
	DB        *pgxpool.Pool
	Catalog   spec.Catalog
	Engine    backtest.Engine
	Backtests *backtest.Service
	Scheduler *schedule.Scheduler
	Settings  *settings.Store
	// Reload lets runners pick up changes immediately instead of on their next poll.
	Reload func(ctx context.Context)
}

type handler struct {
	Deps
	strategies strategies.Store
	monitors   monitor.Store
	paperCache *paperCache
}

func Register(mux *http.ServeMux, d Deps) {
	if d.Reload == nil {
		d.Reload = func(context.Context) {}
	}
	h := &handler{Deps: d, strategies: strategies.Store{DB: d.DB}, monitors: monitor.Store{DB: d.DB},
		paperCache: &paperCache{stats: map[int64]paperStats{}}}
	mux.HandleFunc("POST /strategies", h.createStrategy)
	mux.HandleFunc("GET /strategies", h.listStrategies)
	mux.HandleFunc("GET /strategies/{id}", h.getStrategy)
	mux.HandleFunc("DELETE /strategies/{id}", h.stopStrategy)
	mux.HandleFunc("POST /strategies/validate", h.validateStrategy)
	mux.HandleFunc("POST /backtest", h.startBacktest)
	mux.HandleFunc("GET /backtest/{id}", h.getBacktest)
	mux.HandleFunc("POST /monitors", h.createMonitor)
	mux.HandleFunc("GET /monitors", h.listMonitors)
	mux.HandleFunc("GET /monitors/{id}", h.getMonitor)
	mux.HandleFunc("DELETE /monitors/{id}", h.deleteMonitor)
	mux.HandleFunc("GET /events", h.listEvents)
	mux.HandleFunc("POST /schedule", h.upsertSchedule)
	mux.HandleFunc("GET /schedule", h.listSchedule)
	if d.Settings != nil {
		registerTelegram(mux, d.Settings)
	}
}
