package orchestrator

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"google.golang.org/adk/model"

	"github.com/snehendu098/herdr/internal/llm"
	"github.com/snehendu098/herdr/internal/orchestrator/committee"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
	"github.com/snehendu098/herdr/internal/orchestrator/tools"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/service"
	"github.com/snehendu098/herdr/internal/settings"
)

const (
	RoleChat     = "chat"
	RoleQuick    = "quick"
	RoleDeep     = "deep"
	RoleCompiler = "compiler"

	CONSUMER_RESTART = 5 * time.Second
)

// Register wires the orchestrator into the shared service runner.
func Register(ctx context.Context, mux *http.ServeMux, deps service.Deps) error {
	cfg, err := configure(deps)
	if err != nil {
		return err
	}
	server := newServer(deps, cfg)
	if ok, err := server.LLM.BootstrapGroq(ctx, deps.Env.String("GROQ_API_KEY", "")); err != nil {
		slog.Warn("llm: groq bootstrap failed", "err", err)
	} else if ok {
		slog.Info("llm: bootstrapped Groq connection from env")
	}
	if err := announceSetupCode(ctx, server.Auth); err != nil {
		return err
	}
	server.Register(mux)
	go consumeForever(ctx, func(ctx context.Context) error { return server.Waker.Consume(ctx, deps.DB) })
	return nil
}

// The code is logged once so only someone with access to the host logs can claim the passphrase.
func announceSetupCode(ctx context.Context, auth *Auth) error {
	code, err := auth.PrepareSetup(ctx)
	if err != nil || code == "" {
		return err
	}
	slog.Warn("first-run setup code: " + code + " — enter it at http://localhost:8000/setup")
	return nil
}

type upstreams struct {
	market    *svc.Market
	strategy  *svc.Strategy
	executor  *svc.Executor
	fund      *svc.ExecutorAPI
	forecast  *ForecastRouter
	embedder  Embedder
	rounds    int
	threshold float64
}

func configure(deps service.Deps) (upstreams, error) {
	env := deps.Env
	cfg := upstreams{
		market:    svc.NewMarket(env.String("MARKET_DATA_URL", "http://marketdata:8082")),
		strategy:  svc.NewStrategy(env.String("STRATEGY_URL", "http://strategy:8083")),
		executor:  svc.NewExecutorHTTP(env.String("EXECUTOR_MCP_URL", "http://executor:8085/mcp"), service.MCPToken(env)),
		fund:      svc.NewExecutorAPI(env.String("EXECUTOR_URL", "http://executor:8084")),
		rounds:    env.Int("DEBATE_ROUNDS", committee.DEFAULT_DEBATE_ROUNDS),
		threshold: parseFloat(env.String("FORECAST_P_UP_THRESHOLD", "0.70")),
		forecast:  NewForecastRouter(deps.DB, deps.Settings, env.String("FORECAST_URL", "http://forecast:8090"), env.String("FORECAST_API_TOKEN", "")),
		embedder:  embedderFrom(env.String("EMBED_BASE_URL", ""), env.String("EMBED_MODEL", ""), deps.Settings),
	}
	return cfg, env.Err()
}

func newServer(deps service.Deps, cfg upstreams) *Server {
	store, llmStore := NewStore(deps.DB), llm.NewStore(deps.DB, deps.Settings)
	gw := llm.New(llmStore, llmStore, llm.EventNotifier(deps.DB))
	memory, sessions := NewMemory(deps.DB, cfg.embedder), NewSessions(deps.DB)
	pipeline := &Pipeline{
		Market: cfg.market, Forecast: cfg.forecast, Executor: cfg.executor, Fund: cfg.fund, Decisions: store, Memory: memory,
		Publish: store.Publish, Notify: store.Notify, Threshold: cfg.threshold, Committee: committeeRunner(gw, cfg.rounds),
	}
	llmReady := func(ctx context.Context) bool { _, err := gw.Model(ctx, RoleDeep); return err == nil }
	chat := &Chat{
		Model:    func(ctx context.Context) (model.LLM, error) { return gw.Model(ctx, RoleChat) },
		Tools:    tools.Build(tools.Deps{Market: cfg.market, Forecast: cfg.forecast, Strategy: cfg.strategy, Executor: cfg.executor}),
		Pipeline: pipeline, Memory: memory, Sessions: sessions, Limits: DEFAULT_TURN_LIMITS, Compile: compiler(gw, cfg.strategy),
		Order: pipeline.Order,
	}
	committeeCap := redisx.RateLimiter{Client: deps.Redis, Provider: AGENT_COMMITTEE_RL_KEY, Limit: AGENT_COMMITTEE_PER_DAY, Window: 24 * time.Hour}
	return &Server{
		Auth: NewAuth(deps.Redis, deps.DB), CommitteeCap: committeeCap, Store: store, Executor: cfg.executor, LLM: llmStore, Settings: deps.Settings,
		Gateway: gw, Chat: chat, Sessions: sessions, Waker: NewWaker(pipeline, store, llmReady), Pipeline: pipeline, Forecast: cfg.forecast, Market: cfg.market,
		UnlockWallet:   cfg.fund.UnlockWallet,
		ProposeAsHuman: cfg.fund.ProposeAsHuman,
	}
}

func committeeRunner(gw *llm.Gateway, rounds int) CommitteeFunc {
	return func(ctx context.Context, in committee.Input) (committee.Result, error) {
		quick, err := gw.Model(ctx, RoleQuick)
		if err != nil {
			return committee.Result{}, err
		}
		deep, err := gw.Model(ctx, RoleDeep)
		if err != nil {
			return committee.Result{}, err
		}
		return committee.Run(ctx, committee.Models{Quick: quick, Deep: deep}, rounds, in)
	}
}

func compiler(gw *llm.Gateway, strategy *svc.Strategy) func(context.Context, string) (CompileResult, error) {
	return func(ctx context.Context, text string) (CompileResult, error) {
		m, err := gw.Model(ctx, RoleCompiler)
		if err != nil {
			return CompileResult{}, err
		}
		return CompileStrategy(ctx, m, strategy, text)
	}
}

func embedderFrom(baseURL, model string, store *settings.Store) Embedder {
	if baseURL == "" || model == "" {
		return nil
	}
	return llm.NewEmbedder(baseURL, model, func(ctx context.Context) (string, error) {
		key, err := store.EmbedKey(ctx)
		return key.Value, err
	})
}

// consumeForever restarts the event consumer after connection loss until shutdown.
func consumeForever(ctx context.Context, consume func(context.Context) error) {
	for ctx.Err() == nil {
		if err := consume(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("wake consumer stopped, restarting", "err", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(CONSUMER_RESTART):
		}
	}
}
