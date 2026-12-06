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
	"github.com/snehendu098/herdr/internal/sodax"
)

const (
	HTTP_TIMEOUT        = 15 * time.Second
	CEX_TICK_INTERVAL   = 5 * time.Second
	DEX_TICK_INTERVAL   = 15 * time.Second
	CANDLE_INTERVAL     = time.Minute
	SODAX_RETRY_DELAY   = 500 * time.Millisecond
	DEFAULT_SODAX_LIMIT = 5
	DEFAULT_NEWS_AGENT  = "herdr-marketdata/1.0"
	DEFAULT_HASHIO_URL  = "https://mainnet.hashio.io/api"
	HUB_RESTART_DELAY   = 5 * time.Second
)

type settings struct {
	assets      []string
	binance     Binance
	hyperliquid Hyperliquid
	saucerSwap  *SaucerSwap
	sodax       *sodax.Client
	sodaxLimit  int
	newsFeeds   []string
	newsAgent   string
	chainlink   Chainlink
	divergence  float64
}

func loadSettings(env *config.Env) settings {
	client := &http.Client{Timeout: HTTP_TIMEOUT}
	return settings{
		assets: strings.Split(env.String("MARKET_ASSETS", "HBAR,BTC,ETH"), ","),
		binance: Binance{
			SpotURL:    env.String("BINANCE_API_URL", "https://api.binance.com"),
			FuturesURL: env.String("BINANCE_FUTURES_URL", "https://fapi.binance.com"),
			HTTP:       client,
		},
		hyperliquid: Hyperliquid{URL: env.String("HYPERLIQUID_API_URL", "https://api.hyperliquid.xyz"), HTTP: client},
		saucerSwap: &SaucerSwap{
			URL:    env.String("SAUCERSWAP_API_URL", "https://api.saucerswap.finance"),
			APIKey: env.String("SAUCERSWAP_API_KEY", ""),
			HTTP:   client,
			Quoter: &Quoter{RPCURL: env.String("HASHIO_RPC_URL", DEFAULT_HASHIO_URL), Address: QUOTER_V2_ADDRESS, HTTP: client},
		},
		sodax: &sodax.Client{
			BaseURL: env.String("SODAX_BASE_URL", sodax.DEFAULT_BASE_URL),
			APIKey:  env.FirstOf("SODAX_API", "SODAX_API_KEY"),
			HTTP:    client,
		},
		sodaxLimit: env.Int("SODAX_RATE_LIMIT_PER_SEC", DEFAULT_SODAX_LIMIT),
		newsFeeds:  strings.Split(env.String("NEWS_FEEDS", strings.Join(defaultFeeds, ",")), ","),
		newsAgent:  env.String("SEC_USER_AGENT", DEFAULT_NEWS_AGENT),
		chainlink:  Chainlink{RPCURL: env.String("HASHIO_RPC_URL", DEFAULT_HASHIO_URL), HTTP: client},
		divergence: float64(env.Int("DIVERGENCE_THRESHOLD_PCT", DEFAULT_DIVERGENCE_PCT)),
	}
}

func Register(ctx context.Context, mux *http.ServeMux, deps service.Deps) error {
	cfg := loadSettings(deps.Env)
	if err := deps.Env.Err(); err != nil {
		return err
	}
	hub := &EventHub{DB: deps.DB, Consumer: sseConsumerName()}
	go runEvery(ctx, HUB_RESTART_DELAY, hub.Run)
	api := &API{DB: deps.DB, Redis: deps.Redis, SaucerSwap: cfg.saucerSwap, Sodax: cfg.sodax, Events: hub}
	api.Routes(mux)
	startWorkers(ctx, deps, cfg)
	return nil
}

func startWorkers(ctx context.Context, deps service.Deps, cfg settings) {
	go pollTicks(ctx, deps.Redis, cfg.binance, cfg.assets, CEX_TICK_INTERVAL)
	go pollTicks(ctx, deps.Redis, cfg.hyperliquid, cfg.assets, CEX_TICK_INTERVAL)
	go pollTicks(ctx, deps.Redis, cfg.saucerSwap, cfg.assets, DEX_TICK_INTERVAL)
	go runCandleSync(ctx, deps, cfg)
	for _, source := range []FundingSource{cfg.binance, cfg.hyperliquid} {
		go runEvery(ctx, FUNDING_INTERVAL, func(ctx context.Context) error {
			return syncFunding(ctx, deps.DB, deps.Redis, source, cfg.assets)
		})
	}
	catalog := &Catalog{
		Sodax: cfg.sodax, DB: deps.DB, RetryDelay: SODAX_RETRY_DELAY,
		Limiter: redisx.RateLimiter{Client: deps.Redis, Provider: VenueSodax, Limit: int64(cfg.sodaxLimit), Window: time.Second},
	}
	go runEvery(ctx, CATALOG_REFRESH, catalog.Refresh)
	divergence := &DivergenceCheck{Chainlink: cfg.chainlink, DB: deps.DB, Redis: deps.Redis, ThresholdPct: cfg.divergence, Assets: cfg.assets}
	go runEvery(ctx, DIVERGENCE_INTERVAL, divergence.Run)
	news := &News{Feeds: cfg.newsFeeds, UserAgent: cfg.newsAgent, HTTP: &http.Client{Timeout: HTTP_TIMEOUT}, DB: deps.DB}
	go runEvery(ctx, NEWS_INTERVAL, func(ctx context.Context) error {
		keywords, err := newsKeywords(ctx, deps.DB, cfg.assets)
		if err != nil {
			return err
		}
		return news.Sync(ctx, keywords)
	})
}

func runCandleSync(ctx context.Context, deps service.Deps, cfg settings) {
	runEvery(ctx, CANDLE_INTERVAL, func(ctx context.Context) error {
		return syncCandles(ctx, deps.DB, cfg.binance, cfg.assets)
	})
}

// One cursor per host so replicas each see every event.
func sseConsumerName() string {
	host, _ := os.Hostname()
	return "marketdata-sse:" + host
}
