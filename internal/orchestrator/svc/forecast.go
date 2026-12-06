package svc

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// Kronos may run on a remote CPU/GPU box; an on-demand forecast can take minutes.
const FORECAST_TIMEOUT = 180 * time.Second

type ForecastRequest struct {
	Asset       string   `json:"asset"`
	TF          string   `json:"tf"`
	Candles     []Candle `json:"candles"`
	Horizon     int      `json:"horizon"`
	Paths       int      `json:"paths,omitempty"`
	Temperature float64  `json:"temperature,omitempty"`
	TopP        float64  `json:"top_p,omitempty"`
	// Fresh skips the precomputed forecast, which a replay must not see because it describes the present.
	Fresh bool `json:"-"`
}

type ForecastResult struct {
	PUp       float64    `json:"p_up"`
	Last      string     `json:"last"`
	EndP5     string     `json:"end_p5"`
	EndP50    string     `json:"end_p50"`
	EndP95    string     `json:"end_p95"`
	LowP10    string     `json:"low_p10"`
	Regime    string     `json:"regime"`
	Model     string     `json:"model"`
	LatencyMS int64      `json:"latency_ms"`
	AsOf      *time.Time `json:"as_of,omitempty"`
	Stale     bool       `json:"stale,omitempty"`
}

type Forecast struct{ client }

func NewForecast(base, token string) *Forecast {
	c := newClient(base)
	c.token = token
	c.http = &http.Client{Timeout: FORECAST_TIMEOUT}
	return &Forecast{c}
}

// Run serves the precomputed forecast when fresh and only then pays for an on-demand POST.
func (f *Forecast) Run(ctx context.Context, req ForecastRequest) (ForecastResult, error) {
	if req.Fresh {
		return f.Generate(ctx, req)
	}
	latest, err := f.Latest(ctx, req.Asset, req.TF)
	if err == nil && !latest.Stale {
		return latest, nil
	}
	return f.Generate(ctx, req)
}

func (f *Forecast) Latest(ctx context.Context, asset, tf string) (ForecastResult, error) {
	var out ForecastResult
	err := f.get(ctx, "/forecast/latest", url.Values{"asset": {asset}, "tf": {tf}}, &out)
	return out, err
}

func (f *Forecast) Generate(ctx context.Context, req ForecastRequest) (ForecastResult, error) {
	var out ForecastResult
	err := f.post(ctx, "/forecast", req, &out)
	return out, err
}

type ForecastConfig struct {
	Paths      int      `json:"paths"`
	MaxContext int      `json:"max_context"`
	Watchlist  []string `json:"watchlist"`
	TF         string   `json:"tf"`
}

func (f *Forecast) PushConfig(ctx context.Context, cfg ForecastConfig) error {
	return f.send(ctx, http.MethodPut, "/config", cfg, nil)
}

// Health returns the service health body; device info lives there when the service reports it.
func (f *Forecast) Health(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := f.get(ctx, "/health", nil, &out)
	return out, err
}
