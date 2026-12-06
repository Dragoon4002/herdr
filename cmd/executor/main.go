package main

import (
	"context"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/snehendu098/herdr/internal/config"
	"github.com/snehendu098/herdr/internal/executor/api"
	"github.com/snehendu098/herdr/internal/executor/approvals"
	"github.com/snehendu098/herdr/internal/executor/audit"
	"github.com/snehendu098/herdr/internal/executor/engine"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/limitorders"
	"github.com/snehendu098/herdr/internal/executor/paper"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/executor/wallet"
	"github.com/snehendu098/herdr/internal/hedera"
	"github.com/snehendu098/herdr/internal/service"
	"github.com/snehendu098/herdr/internal/settings"
	"github.com/snehendu098/herdr/internal/sodax"
)

const (
	HTTP_TIMEOUT      = 15 * time.Second
	STALE_SWEEP_EVERY = time.Minute
	READ_HEADER_LIMIT = 10 * time.Second
)

type envConfig struct {
	mirrorURL, sodaxURL, marketURL  string
	mcpToken, mcpAddr, paperBalance string
	priceVenues, oracleVenues       []string
	settleTimeout                   time.Duration
}

func main() {
	if err := service.Run("executor", register); err != nil {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}

func load(env *config.Env) envConfig {
	return envConfig{
		mirrorURL:     env.String("MIRROR_NODE_URL", hedera.DEFAULT_MIRROR_URL),
		sodaxURL:      env.String("SODAX_BASE_URL", sodax.DEFAULT_BASE_URL),
		marketURL:     env.String("MARKET_DATA_URL", "http://marketdata:8082"),
		mcpToken:      service.MCPToken(env),
		mcpAddr:       ":" + env.String("MCP_PORT", "8085"),
		paperBalance:  env.String("PAPER_BALANCE_USD", "10000"),
		priceVenues:   list(env.String("PRICE_VENUES", "saucerswap,sodax")),
		oracleVenues:  list(env.String("ORACLE_VENUES", "pyth,chainlink")),
		settleTimeout: env.Duration("SODAX_SETTLE_TIMEOUT", 2*time.Minute),
	}
}

func list(csv string) []string {
	var out []string
	for _, item := range strings.Split(csv, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func register(ctx context.Context, mux *http.ServeMux, deps service.Deps) error {
	cfg := load(deps.Env)
	if err := deps.Env.Err(); err != nil {
		return err
	}
	if err := ledger.SeedPaper(ctx, deps.DB, trade.USD(cfg.paperBalance)); err != nil {
		return err
	}
	core, err := build(ctx, cfg, deps)
	if err != nil {
		return err
	}
	(&api.HTTP{Core: core}).Register(mux)
	startBackground(ctx, cfg, deps, core)
	return nil
}

func build(ctx context.Context, cfg envConfig, deps service.Deps) (api.Core, error) {
	client := &http.Client{Timeout: HTTP_TIMEOUT}
	quoter := engine.MarketQuoter{BaseURL: cfg.marketURL, HTTP: client}
	mirror := hedera.Mirror{BaseURL: cfg.mirrorURL, HTTP: client}
	w := wallet.New(deps.DB, mirror)
	sodaxBase := &sodax.Client{BaseURL: cfg.sodaxURL, HTTP: client}
	sodaxKey := valueOf(deps.Settings.SODAXKey)
	live := &engine.Live{Wallet: w, Mirror: mirror, SodaxBase: sodaxBase, DB: deps.DB,
		Background: ctx, SettleTimeout: cfg.settleTimeout, RPCURL: valueOf(deps.Settings.HederaRPC), SODAXKey: sodaxKey}
	eng := &engine.Engine{DB: deps.DB, Prices: engine.RedisPrices{Client: deps.Redis, Now: time.Now},
		Quotes: quoter, StockMarketOpen: quoter.StockMarketOpen, Live: live,
		Audit: &audit.Log{DB: deps.DB, Publisher: live.AuditPublisher},
		Cfg:   engine.Config{PriceVenues: cfg.priceVenues, OracleVenues: cfg.oracleVenues}, Now: time.Now, SODAXKey: sodaxKey}
	return api.Core{Engine: eng, Wallet: w, Live: live, Settings: deps.Settings, SodaxBase: sodaxBase}, nil
}

func valueOf(read func(context.Context) (settings.Value, error)) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		v, err := read(ctx)
		return v.Value, err
	}
}

func startBackground(ctx context.Context, cfg envConfig, deps service.Deps, core api.Core) {
	if cfg.mcpToken == "" {
		slog.Warn("executor: EXECUTOR_MCP_TOKEN unset; mcp server disabled")
	} else {
		go serveMCP(ctx, cfg.mcpAddr, core.MCPHandler(cfg.mcpToken))
	}
	go approvals.RunExpiry(ctx, deps.DB)
	go runLoops(ctx, deps, core, cfg.priceVenues)
}

func runLoops(ctx context.Context, deps service.Deps, core api.Core, priceVenues []string) {
	defer core.Live.Close()
	if err := core.Live.ResumeSettles(ctx); err != nil {
		slog.Warn("executor: resume sodax settles", "err", err)
	}
	go sweepStale(ctx, core, priceVenues)
	if err := (paper.Matcher{DB: deps.DB}).Run(ctx, deps.Redis); err != nil && ctx.Err() == nil {
		slog.Error("executor: paper matcher stopped", "err", err)
	}
	<-ctx.Done()
}

// The gateway does not route the MCP port; the bearer token guards it within the compose network.
func serveMCP(ctx context.Context, addr string, handler http.Handler) {
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: READ_HEADER_LIMIT}
	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background())
	}()
	slog.Info("executor: mcp listening", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("executor: mcp server", "err", err)
	}
}

func sweepStale(ctx context.Context, core api.Core, venues []string) {
	ticker := time.NewTicker(STALE_SWEEP_EVERY)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			markStale(ctx, core.Engine, venues, now)
			if err := core.Live.Reconcile(ctx); err != nil {
				slog.Warn("executor: reconcile", "err", err)
			}
		}
	}
}

func markStale(ctx context.Context, eng *engine.Engine, venues []string, now time.Time) {
	limits, err := policy.LoadLimits(ctx, eng.DB)
	if err != nil {
		slog.Warn("executor: stale sweep", "err", err)
		return
	}
	price := func(asset string) (*big.Rat, bool) {
		p := eng.Prices.Price(ctx, asset, venues)
		return p.Px, p.Px != nil && !p.Stale
	}
	if _, err := limitorders.MarkStale(ctx, eng.DB, now, limits, price); err != nil {
		slog.Warn("executor: stale sweep", "err", err)
	}
}
