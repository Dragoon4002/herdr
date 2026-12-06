package marketdata

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/snehendu098/herdr/internal/config"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/service"
	"github.com/snehendu098/herdr/internal/settings"
	"github.com/snehendu098/herdr/internal/sodax"
)

const (
	HTTP_TIMEOUT        = 15 * time.Second
	CEX_TICK_INTERVAL   = 5 * time.Second
	DEX_TICK_INTERVAL   = 5 * time.Second
	STOCK_TICK_INTERVAL = 15 * time.Second
	CANDLE_INTERVAL     = time.Minute
	SODAX_RETRY_DELAY   = 500 * time.Millisecond
	DEFAULT_SODAX_LIMIT = 5
	DEFAULT_NEWS_AGENT  = "herdr-marketdata/1.0"
	HUB_RESTART_DELAY   = 5 * time.Second
	// Hyperliquid weighs candleSnapshot heavily; 13 tokens x 3 timeframes each minute would crowd the rate limit.
	HTOKEN_CANDLE_INTERVAL = 5 * time.Minute
)

type serviceConfig struct {
	assets      []string
	stocks      []string
	binance     Binance
	hyperliquid Hyperliquid
	hyperWS     string
	saucerSwap  *SaucerSwap
	sodax       SodaxSource
	sodaxLimit  int
	newsFeeds   []string
	newsAgent   string
	chainlink   Chainlink
	divergence  float64
	testnet     bool
	deployments Deployments
}

func DeploymentsPath(env *config.Env) string {
	return env.String("HERDR_DEPLOYMENTS", DEFAULT_DEPLOYMENTS)
}

// The Hedera RPC and SODAX key are user settings: read per use so onboarding changes apply live.
func loadConfig(env *config.Env, store *settings.Store) serviceConfig {
	client := &http.Client{Timeout: HTTP_TIMEOUT}
	rpcURL := settingValue(store.HederaRPC)
	sodaxKey := settingValue(store.SODAXKey)
	return serviceConfig{
		assets:      strings.Split(env.String("MARKET_ASSETS", "HBAR,BTC,ETH"), ","),
		stocks:      strings.Split(env.String("STOCK_ASSETS", "NVDA,AAPL,TSLA,SPY"), ","),
		binance:     loadBinance(env, client),
		hyperliquid: Hyperliquid{URL: env.String("HYPERLIQUID_API_URL", "https://api.hyperliquid.xyz"), HTTP: client},
		hyperWS:     env.String("HYPERLIQUID_WS_URL", HYPERLIQUID_WS_URL),
		saucerSwap:  loadSaucerSwap(env, client, rpcURL),
		sodax:       SodaxSource{BaseURL: env.String("SODAX_BASE_URL", sodax.DEFAULT_BASE_URL), HTTP: client, Key: sodaxKey},
		sodaxLimit:  env.Int("SODAX_RATE_LIMIT_PER_SEC", DEFAULT_SODAX_LIMIT),
		newsFeeds:   strings.Split(env.String("NEWS_FEEDS", strings.Join(defaultFeeds, ",")), ","),
		newsAgent:   env.String("SEC_USER_AGENT", DEFAULT_NEWS_AGENT),
		chainlink:   Chainlink{RPC: rpcURL, HTTP: client},
		divergence:  float64(env.Int("DIVERGENCE_THRESHOLD_PCT", DEFAULT_DIVERGENCE_PCT)),
		testnet:     env.String("HERDR_NETWORK", NetworkTestnet) == NetworkTestnet,
	}
}

func settingValue(read func(context.Context) (settings.Value, error)) Setting {
	return func(ctx context.Context) (string, error) {
		value, err := read(ctx)
		return value.Value, err
	}
}

func loadBinance(env *config.Env, client *http.Client) Binance {
	return Binance{
		SpotURL:    env.String("BINANCE_API_URL", "https://api.binance.com"),
		FuturesURL: env.String("BINANCE_FUTURES_URL", "https://fapi.binance.com"),
		HTTP:       client,
	}
}

func loadSaucerSwap(env *config.Env, client *http.Client, rpcURL Setting) *SaucerSwap {
	return &SaucerSwap{
		URL:    env.String("SAUCERSWAP_API_URL", "https://api.saucerswap.finance"),
		APIKey: env.String("SAUCERSWAP_API_KEY", ""),
		HTTP:   client,
		Quoter: &Quoter{RPC: rpcURL, Address: QUOTER_V2_ADDRESS, HTTP: client},
	}
}

func Register(ctx context.Context, mux *http.ServeMux, deps service.Deps) error {
	cfg := loadConfig(deps.Env, deps.Settings)
	if err := deps.Env.Err(); err != nil {
		return err
	}
	var err error
	if cfg.deployments, err = LoadDeployments(DeploymentsPath(deps.Env)); err != nil {
		return err
	}
	hub := &EventHub{DB: deps.DB, Consumer: sseConsumerName()}
	go runEvery(ctx, HUB_RESTART_DELAY, hub.Run)
	api := &API{DB: deps.DB, Redis: deps.Redis, SaucerSwap: cfg.saucerSwap, Sodax: cfg.sodax, Events: hub,
		HTokens: cfg.deployments, Testnet: cfg.testnet}
	api.Routes(mux)
	startPriceWorkers(ctx, deps, cfg)
	startHTokenWorkers(ctx, deps, cfg)
	if !cfg.testnet {
		startSodaxWorkers(ctx, deps, cfg)
	}
	startNewsWorkers(ctx, deps, cfg)
	return nil
}

func startHTokenWorkers(ctx context.Context, deps service.Deps, cfg serviceConfig) {
	stream := &HTokenStream{URL: cfg.hyperWS, Tokens: cfg.deployments.Tokens, Publish: func(ctx context.Context, tick redisx.Tick) error {
		return redisx.PublishTick(ctx, deps.Redis, tick)
	}}
	go stream.Run(ctx)
	feed := HTokenFeed{Hyperliquid: cfg.hyperliquid, Tokens: cfg.deployments.Tokens, Live: stream.Live}
	symbols := cfg.deployments.Symbols()
	go pollTicks(ctx, deps.Redis, feed, symbols, CEX_TICK_INTERVAL)
	go runEvery(ctx, HTOKEN_CANDLE_INTERVAL, func(ctx context.Context) error {
		return syncCandles(ctx, deps.DB, feed, symbols)
	})
	stale := &StaleWatch{DB: deps.DB, Redis: deps.Redis, Assets: symbols, Venues: []string{VenueHyperliquid}}
	go runEvery(ctx, STALE_CHECK_INTERVAL, stale.Run)
}

// SODAX and SaucerSwap only serve mainnet; the testnet desk prices h-tokens from Hyperliquid instead.
func startSodaxWorkers(ctx context.Context, deps service.Deps, cfg serviceConfig) {
	go pollTicks(ctx, deps.Redis, cfg.saucerSwap, cfg.assets, DEX_TICK_INTERVAL)
	stockTicks := SodaxTicks{Sodax: cfg.sodax, DB: deps.DB, Limiter: sodaxLimiter(deps, cfg)}
	go pollTicks(ctx, deps.Redis, stockTicks, cfg.stocks, STOCK_TICK_INTERVAL)
	catalog := &Catalog{Sodax: cfg.sodax, DB: deps.DB, RetryDelay: SODAX_RETRY_DELAY, Limiter: sodaxLimiter(deps, cfg)}
	go runEvery(ctx, CATALOG_REFRESH, catalog.Refresh)
}

func startPriceWorkers(ctx context.Context, deps service.Deps, cfg serviceConfig) {
	go pollTicks(ctx, deps.Redis, cfg.binance, cfg.assets, CEX_TICK_INTERVAL)
	go pollTicks(ctx, deps.Redis, cfg.hyperliquid, cfg.assets, CEX_TICK_INTERVAL)
	go runEvery(ctx, CANDLE_INTERVAL, func(ctx context.Context) error {
		return syncCandles(ctx, deps.DB, cfg.binance, cfg.assets)
	})
	for _, source := range []FundingSource{cfg.binance, cfg.hyperliquid} {
		go runEvery(ctx, FUNDING_INTERVAL, func(ctx context.Context) error {
			return syncFunding(ctx, deps.DB, deps.Redis, source, cfg.assets)
		})
	}
	divergence := &DivergenceCheck{Chainlink: cfg.chainlink, DB: deps.DB, Redis: deps.Redis, ThresholdPct: cfg.divergence, Assets: cfg.assets}
	go runEvery(ctx, DIVERGENCE_INTERVAL, divergence.Run)
	stale := &StaleWatch{DB: deps.DB, Redis: deps.Redis, Assets: cfg.assets, Venues: priceVenues}
	go runEvery(ctx, STALE_CHECK_INTERVAL, stale.Run)
}

func startNewsWorkers(ctx context.Context, deps service.Deps, cfg serviceConfig) {
	news := &News{Feeds: cfg.newsFeeds, UserAgent: cfg.newsAgent, HTTP: &http.Client{Timeout: HTTP_TIMEOUT}, DB: deps.DB}
	go runEvery(ctx, NEWS_INTERVAL, func(ctx context.Context) error {
		keywords, err := newsKeywords(ctx, deps.DB, cfg.assets)
		if err != nil {
			return err
		}
		return news.Sync(ctx, keywords)
	})
}

// One cursor per host so replicas each see every event.
func sseConsumerName() string {
	host, _ := os.Hostname()
	return "marketdata-sse:" + host
}

func sodaxLimiter(deps service.Deps, cfg serviceConfig) redisx.RateLimiter {
	return redisx.RateLimiter{Client: deps.Redis, Provider: VenueSodax, Limit: int64(cfg.sodaxLimit), Window: time.Second}
}
