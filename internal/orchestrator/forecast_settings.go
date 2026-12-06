package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/llm"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

const (
	BackendBuiltinCPU = "builtin_cpu"
	BackendBuiltinGPU = "builtin_gpu"
	BackendNative     = "native"
	BackendRemote     = "remote"
	BackendOff        = "off"

	PresetFast     = "fast"
	PresetBalanced = "balanced"
	PresetPrecise  = "precise"
	PresetCustom   = "custom"

	FORECAST_SETTINGS_KEY = "forecast_settings"
	FORECAST_TOKEN_SECRET = "forecast_token"
	NATIVE_FORECAST_URL   = "http://host.docker.internal:8090"
	DEFAULT_FORECAST_TF   = "1h"
	TEST_ASSET            = "HBAR"
)

var (
	ErrForecastOff     = errors.New("forecast: backend off")
	ErrInvalidSettings = errors.New("forecast: invalid settings")

	BACKENDS = []string{BackendBuiltinCPU, BackendBuiltinGPU, BackendNative, BackendRemote, BackendOff}
	PRESETS  = map[string][2]int{PresetFast: {20, 128}, PresetBalanced: {30, 256}, PresetPrecise: {100, 512}}
)

type ForecastSettings struct {
	Backend    string   `json:"backend"`
	URL        string   `json:"url"`
	TokenSet   bool     `json:"token_set"`
	Preset     string   `json:"preset"`
	Paths      int      `json:"paths"`
	MaxContext int      `json:"max_context"`
	Watchlist  []string `json:"watchlist"`
	TF         string   `json:"tf"`
	PushError  string   `json:"push_error,omitempty"`
}

type ForecastUpdate struct {
	Backend    string   `json:"backend"`
	URL        string   `json:"url"`
	Token      *string  `json:"token"`
	Preset     string   `json:"preset"`
	Paths      int      `json:"paths"`
	MaxContext int      `json:"max_context"`
	Watchlist  []string `json:"watchlist"`
	TF         string   `json:"tf"`
}

type ForecastTest struct {
	Reachable bool     `json:"reachable"`
	Device    string   `json:"device,omitempty"`
	LatencyMS int64    `json:"latency_ms"`
	PUp       *float64 `json:"p_up,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// ForecastRouter picks the Kronos backend from user settings; the token lives only in the vault.
type ForecastRouter struct {
	pool         *pgxpool.Pool
	secrets      llm.Secrets
	builtinURL   string
	builtinToken string
	mu           sync.Mutex
	loaded       bool
	current      ForecastSettings
	token        string
}

func NewForecastRouter(pool *pgxpool.Pool, secrets llm.Secrets, builtinURL, builtinToken string) *ForecastRouter {
	return &ForecastRouter{pool: pool, secrets: secrets, builtinURL: builtinURL, builtinToken: builtinToken}
}

func defaultForecast() ForecastSettings {
	p := PRESETS[PresetBalanced]
	return ForecastSettings{
		Backend: BackendBuiltinCPU, Preset: PresetBalanced, Paths: p[0], MaxContext: p[1], TF: DEFAULT_FORECAST_TF, Watchlist: []string{},
	}
}

func (r *ForecastRouter) Settings(ctx context.Context) (ForecastSettings, error) {
	s, _, err := r.load(ctx)
	return s, err
}

func (r *ForecastRouter) load(ctx context.Context) (ForecastSettings, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.loaded {
		return r.current, r.token, nil
	}
	s, err := r.read(ctx)
	if err != nil {
		return ForecastSettings{}, "", err
	}
	token, _, err := r.secrets.Secret(ctx, FORECAST_TOKEN_SECRET)
	if err != nil {
		return ForecastSettings{}, "", err
	}
	s.TokenSet = token != ""
	r.current, r.token, r.loaded = s, token, true
	return s, token, nil
}

func (r *ForecastRouter) read(ctx context.Context) (ForecastSettings, error) {
	s := defaultForecast()
	err := r.pool.QueryRow(ctx, `SELECT value FROM agent.user_profile WHERE key = $1`, FORECAST_SETTINGS_KEY).Scan(&s)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultForecast(), nil
	}
	return s, err
}

func (r *ForecastRouter) Update(ctx context.Context, in ForecastUpdate) (ForecastSettings, error) {
	_, prevToken, err := r.load(ctx)
	if err != nil {
		return ForecastSettings{}, err
	}
	next, token, err := r.apply(ctx, prevToken, in)
	if err != nil {
		return ForecastSettings{}, err
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO agent.user_profile (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, FORECAST_SETTINGS_KEY, next); err != nil {
		return ForecastSettings{}, fmt.Errorf("forecast: save settings: %w", err)
	}
	r.mu.Lock()
	r.current, r.token = next, token
	r.mu.Unlock()
	if err := r.push(ctx, next, token); err != nil {
		next.PushError = err.Error()
	}
	return next, nil
}

func (r *ForecastRouter) apply(ctx context.Context, token string, in ForecastUpdate) (ForecastSettings, string, error) {
	if err := validateUpdate(in); err != nil {
		return ForecastSettings{}, "", err
	}
	next := ForecastSettings{
		Backend: in.Backend, URL: in.URL, Preset: orDefault(in.Preset, PresetBalanced),
		Watchlist: orEmpty(in.Watchlist), TF: orDefault(in.TF, DEFAULT_FORECAST_TF), Paths: in.Paths, MaxContext: in.MaxContext,
	}
	if p, ok := PRESETS[next.Preset]; ok {
		next.Paths, next.MaxContext = p[0], p[1]
	}
	if in.Token != nil {
		if err := r.secrets.SetSecret(ctx, FORECAST_TOKEN_SECRET, *in.Token); err != nil {
			return ForecastSettings{}, "", err
		}
		token = *in.Token
	}
	next.TokenSet = token != ""
	return next, token, nil
}

func validateUpdate(in ForecastUpdate) error {
	switch {
	case !slices.Contains(BACKENDS, in.Backend):
		return fmt.Errorf("%w: backend %q", ErrInvalidSettings, in.Backend)
	case in.Backend == BackendRemote && in.URL == "":
		return fmt.Errorf("%w: remote backend needs url", ErrInvalidSettings)
	case in.Preset == PresetCustom && (in.Paths <= 0 || in.MaxContext <= 0):
		return fmt.Errorf("%w: custom preset needs paths and max_context", ErrInvalidSettings)
	case in.Preset != "" && in.Preset != PresetCustom && PRESETS[in.Preset] == [2]int{}:
		return fmt.Errorf("%w: preset %q", ErrInvalidSettings, in.Preset)
	}
	return nil
}

func (r *ForecastRouter) push(ctx context.Context, s ForecastSettings, token string) error {
	client := r.client(s, token)
	if client == nil {
		return nil
	}
	return client.PushConfig(ctx, svc.ForecastConfig{Paths: s.Paths, MaxContext: s.MaxContext, Watchlist: s.Watchlist, TF: s.TF})
}

func (r *ForecastRouter) client(s ForecastSettings, token string) *svc.Forecast {
	switch s.Backend {
	case BackendOff:
		return nil
	case BackendRemote:
		return svc.NewForecast(s.URL, token)
	case BackendNative:
		return svc.NewForecast(orDefault(s.URL, NATIVE_FORECAST_URL), token)
	}
	// The env token belongs to the compose forecast service only; user-set URLs never see it.
	return svc.NewForecast(r.builtinURL, firstNonEmpty(token, r.builtinToken))
}

func (r *ForecastRouter) backend(ctx context.Context) (*svc.Forecast, ForecastSettings, error) {
	s, token, err := r.load(ctx)
	if err != nil {
		return nil, s, err
	}
	client := r.client(s, token)
	if client == nil {
		return nil, s, ErrForecastOff
	}
	return client, s, nil
}

// Latest proxies the precomputed forecast so the browser never holds the backend token.
func (r *ForecastRouter) Latest(ctx context.Context, asset, tf string) (svc.ForecastResult, error) {
	client, s, err := r.backend(ctx)
	if err != nil {
		return svc.ForecastResult{}, err
	}
	return client.Latest(ctx, asset, orDefault(tf, s.TF))
}

func (r *ForecastRouter) Run(ctx context.Context, req svc.ForecastRequest) (svc.ForecastResult, error) {
	client, s, err := r.backend(ctx)
	if err != nil {
		return svc.ForecastResult{}, err
	}
	req.Paths = s.Paths
	req.Candles = req.Candles[max(0, len(req.Candles)-s.MaxContext):]
	return client.Run(ctx, req)
}

// Test runs one real on-demand forecast so the user sees end-to-end latency on the chosen backend.
func (r *ForecastRouter) Test(ctx context.Context, asset string, candles []svc.Candle) ForecastTest {
	client, s, err := r.backend(ctx)
	if err != nil {
		return ForecastTest{Error: err.Error()}
	}
	out := ForecastTest{}
	if health, err := client.Health(ctx); err == nil {
		out.Reachable = true
		out.Device, _ = health["device"].(string)
	}
	start := time.Now()
	res, err := client.Generate(ctx, svc.ForecastRequest{Asset: asset, TF: s.TF, Candles: candles[max(0, len(candles)-s.MaxContext):],
		Horizon: FORECAST_HORIZON, Paths: s.Paths})
	out.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.Reachable, out.PUp = true, &res.PUp
	return out
}

func orEmpty(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}
