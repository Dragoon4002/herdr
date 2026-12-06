package orchestrator

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/snehendu098/herdr/internal/llm"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
	"github.com/snehendu098/herdr/internal/orchestrator/tools"
	"github.com/snehendu098/herdr/internal/settings"
)

type connectionInput struct {
	Name             string            `json:"name"`
	Type             string            `json:"type"`
	BaseURL          string            `json:"base_url"`
	APIKey           string            `json:"api_key"`
	Headers          map[string]string `json:"headers"`
	ExtraParams      map[string]any    `json:"extra_params"`
	TLSMode          string            `json:"tls_mode"`
	CAPEM            string            `json:"ca_pem"`
	TimeoutS         int               `json:"timeout_s"`
	MaxConcurrency   int               `json:"max_concurrency"`
	DailyTokenBudget int64             `json:"daily_token_budget"`
	Unlimited        bool              `json:"unlimited"`
}

func (in connectionInput) connection() llm.Connection {
	return llm.Connection{
		Name: in.Name, Type: in.Type, BaseURL: in.BaseURL, APIKey: in.APIKey, Headers: in.Headers, ExtraParams: in.ExtraParams,
		TLSMode: in.TLSMode, CAPEM: in.CAPEM, Timeout: time.Duration(in.TimeoutS) * time.Second,
		MaxConcurrency: in.MaxConcurrency, DailyTokenBudget: in.DailyTokenBudget, Unlimited: in.Unlimited,
	}
}

func (s *Server) connections(w http.ResponseWriter, r *http.Request) {
	list, err := s.LLM.ListConnections(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections": orEmptySlice(list)})
}

func (s *Server) createConnection(w http.ResponseWriter, r *http.Request) {
	var in connectionInput
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Name == "" || !slices.Contains([]string{llm.TypeOpenAI, llm.TypeAnthropic}, in.Type) {
		writeError(w, http.StatusBadRequest, "invalid_connection", "name and type (openai|anthropic) are required")
		return
	}
	id, err := s.LLM.CreateConnection(r.Context(), in.connection())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) deleteConnection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.LLM.DeleteConnection(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) testConnection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		Model string `json:"model"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	conn, err := s.LLM.Connection(r.Context(), id)
	if errors.Is(err, llm.ErrNotConfigured) {
		writeError(w, http.StatusNotFound, "not_found", "connection not found")
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	result := s.Gateway.Probe(r.Context(), llm.Binding{Conn: conn, Model: req.Model})
	_ = s.LLM.SaveTest(r.Context(), id, result)
	writeJSON(w, http.StatusOK, result)
}

type modelsInput struct {
	Type         string `json:"type"`
	BaseURL      string `json:"base_url"`
	APIKey       string `json:"api_key"`
	ConnectionID int64  `json:"connection_id"`
}

func (s *Server) listModels(w http.ResponseWriter, r *http.Request) {
	var in modelsInput
	if !decodeBody(w, r, &in) {
		return
	}
	conn, ok := s.modelsConnection(w, r, in)
	if !ok {
		return
	}
	models, err := llm.ListModels(r.Context(), conn)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]any{"models": orEmptySlice(models)})
	case errors.Is(err, llm.ErrKeyRejected):
		// Upstream 401 must not look like the caller's own session expiring.
		writeError(w, http.StatusUnprocessableEntity, "invalid_api_key", "the provider rejected that API key")
	case errors.Is(err, llm.ErrUnknownType):
		writeError(w, http.StatusBadRequest, "invalid_connection", "type must be openai or anthropic")
	default:
		writeError(w, http.StatusBadGateway, "models_unavailable", err.Error())
	}
}

func (s *Server) modelsConnection(w http.ResponseWriter, r *http.Request, in modelsInput) (llm.Connection, bool) {
	if in.ConnectionID == 0 {
		return llm.Connection{Type: in.Type, BaseURL: in.BaseURL, APIKey: in.APIKey}, true
	}
	conn, err := s.LLM.Connection(r.Context(), in.ConnectionID)
	if errors.Is(err, llm.ErrNotConfigured) {
		writeError(w, http.StatusNotFound, "not_found", "connection not found")
		return conn, false
	}
	if err != nil {
		writeErr(w, err)
		return conn, false
	}
	return conn, true
}

func (s *Server) embedding(w http.ResponseWriter, r *http.Request) {
	key, err := s.Settings.EmbedKey(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"api_key_set": key.Value != "", "source": key.Source})
}

func (s *Server) setEmbedding(w http.ResponseWriter, r *http.Request) {
	var in struct {
		APIKey string `json:"api_key"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.APIKey == "" {
		writeError(w, http.StatusBadRequest, "api_key_required", "api_key is required")
		return
	}
	if err := s.Settings.SetSecret(r.Context(), settings.EMBED_KEY, in.APIKey); err != nil {
		writeErr(w, err)
		return
	}
	s.embedding(w, r)
}

func (s *Server) roles(w http.ResponseWriter, r *http.Request) {
	list, err := s.LLM.Roles(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": orEmptySlice(list)})
}

func (s *Server) setRole(w http.ResponseWriter, r *http.Request) {
	var in llm.RoleBinding
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Role == "" || in.Model == "" || in.ConnectionID == 0 {
		writeError(w, http.StatusBadRequest, "invalid_role", "role, connection_id and model are required")
		return
	}
	if err := s.LLM.SetRole(r.Context(), in.Role, in.ConnectionID, in.Model); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func (s *Server) tokens(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Tokens(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": orEmptySlice(list)})
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string   `json:"name"`
		Client string   `json:"client"`
		Scopes []string `json:"scopes"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Name == "" || in.Client == "" {
		writeError(w, http.StatusBadRequest, "invalid_token", "name and client are required")
		return
	}
	t, plain, err := s.Store.CreateToken(r.Context(), in.Name, in.Client, in.Scopes)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": plain, "agent_token": t})
}

func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.Store.RevokeToken(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": id})
}

func (s *Server) forecastSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.Forecast.Settings(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) updateForecastSettings(w http.ResponseWriter, r *http.Request) {
	var in ForecastUpdate
	if !decodeBody(w, r, &in) {
		return
	}
	settings, err := s.Forecast.Update(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) forecastLatest(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("asset") == "" {
		writeError(w, http.StatusBadRequest, "asset_required", "asset is required")
		return
	}
	res, err := s.Forecast.Latest(r.Context(), q.Get("asset"), q.Get("tf"))
	var upstream *svc.APIError
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, res)
	case errors.As(err, &upstream) && upstream.Status == http.StatusNotFound:
		writeError(w, http.StatusNotFound, "not_ready", "no precomputed forecast yet")
	case errors.Is(err, ErrForecastOff):
		writeError(w, http.StatusConflict, "forecast_off", err.Error())
	default:
		// Upstream auth failures must not look like the caller's own 401.
		writeError(w, http.StatusBadGateway, "forecast_unavailable", "forecast backend unavailable")
	}
}

func (s *Server) testForecast(w http.ResponseWriter, r *http.Request) {
	settings, err := s.Forecast.Settings(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	asset := TEST_ASSET
	if len(settings.Watchlist) > 0 {
		asset = settings.Watchlist[0]
	}
	candles, err := s.Market.History(r.Context(), asset, settings.TF, time.Now().Add(-tools.ForecastLookback(settings.TF)), time.Time{})
	if err != nil {
		writeJSON(w, http.StatusOK, ForecastTest{Error: "market data: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.Forecast.Test(r.Context(), asset, orEmptySlice[svc.Candle](candles)))
}
