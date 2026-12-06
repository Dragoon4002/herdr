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
	env := deps.Env
	market := svc.NewMarket(env.String("MARKET_DATA_URL", "http://marketdata:8082"))
	strategy := svc.NewStrategy(env.String("STRATEGY_URL", "http://strategy:8083"))
	executor := svc.NewExecutorHTTP(env.String("EXECUTOR_MCP_URL", "http://executor:8084/mcp"))
	rounds := env.Int("DEBATE_ROUNDS", committee.DEFAULT_DEBATE_ROUNDS)
	threshold := parseFloat(env.String("FORECAST_P_UP_THRESHOLD", "0.70"))
	passphrase := env.String("HERDR_MASTER_PASSPHRASE", "")
	cipher := passphraseCipher(passphrase)
	forecast := NewForecastRouter(deps.DB, cipher, env.String("FORECAST_URL", "http://forecast:8090"), env.String("FORECAST_API_TOKEN", ""))
	embedder := embedderFrom(env.String("EMBED_BASE_URL", ""), env.String("EMBED_API_KEY", ""), env.String("EMBED_MODEL", ""))
	if err := env.Err(); err != nil {
		return err
	}

	store := NewStore(deps.DB)
	llmStore := llm.NewStore(deps.DB, cipher)
	gw := llm.New(llmStore, llmStore, llm.EventNotifier(deps.DB))
	memory := NewMemory(deps.DB, embedder)
	sessions := NewSessions(deps.DB)
	pipeline := &Pipeline{
		Market: market, Forecast: forecast, Executor: executor, Decisions: store, Memory: memory,
		Publish: store.Publish, Threshold: threshold, Committee: committeeRunner(gw, rounds),
	}
	llmReady := func(ctx context.Context) bool { _, err := gw.Model(ctx, RoleDeep); return err == nil }
	waker := NewWaker(pipeline, store, llmReady)
	chat := &Chat{
		Model:    func(ctx context.Context) (model.LLM, error) { return gw.Model(ctx, RoleChat) },
		Tools:    tools.Build(tools.Deps{Market: market, Forecast: forecast, Strategy: strategy, Executor: executor}),
		Pipeline: pipeline, Memory: memory, Sessions: sessions, Limits: DEFAULT_TURN_LIMITS,
		Compile: compiler(gw, strategy),
	}
	committeeCap := redisx.RateLimiter{Client: deps.Redis, Provider: AGENT_COMMITTEE_RL_KEY, Limit: AGENT_COMMITTEE_PER_DAY, Window: 24 * time.Hour}
	server := &Server{Auth: NewAuth(deps.Redis, passphrase), CommitteeCap: committeeCap, Store: store, Executor: executor, LLM: llmStore, Gateway: gw, Chat: chat, Sessions: sessions, Waker: waker, Forecast: forecast, Market: market}
	server.Register(mux)
	go consumeForever(ctx, func(ctx context.Context) error { return waker.Consume(ctx, deps.DB) })
	return nil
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

func passphraseCipher(passphrase string) llm.Cipher {
	if passphrase == "" {
		slog.Warn("HERDR_MASTER_PASSPHRASE not set: LLM keys and forecast tokens cannot be stored")
		return nil
	}
	return llm.NewPassphraseCipher(passphrase)
}

func embedderFrom(baseURL, apiKey, model string) Embedder {
	if baseURL == "" || model == "" {
		return nil
	}
	return llm.NewEmbedder(baseURL, apiKey, model)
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
