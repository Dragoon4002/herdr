package svc

import "context"

type ForecastRequest struct {
	Asset       string   `json:"asset"`
	TF          string   `json:"tf"`
	Candles     []Candle `json:"candles"`
	Horizon     int      `json:"horizon"`
	Paths       int      `json:"paths,omitempty"`
	Temperature float64  `json:"temperature,omitempty"`
	TopP        float64  `json:"top_p,omitempty"`
}

type ForecastResult struct {
	PUp       float64 `json:"p_up"`
	Last      string  `json:"last"`
	EndP5     string  `json:"end_p5"`
	EndP50    string  `json:"end_p50"`
	EndP95    string  `json:"end_p95"`
	LowP10    string  `json:"low_p10"`
	Regime    string  `json:"regime"`
	Model     string  `json:"model"`
	LatencyMS int64   `json:"latency_ms"`
}

type Forecast struct{ client }

func NewForecast(base string) *Forecast { return &Forecast{newClient(base)} }

func (f *Forecast) Run(ctx context.Context, req ForecastRequest) (ForecastResult, error) {
	var out ForecastResult
	err := f.post(ctx, "/forecast", req, &out)
	return out, err
}
