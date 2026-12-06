package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"google.golang.org/adk/session"

	"github.com/snehendu098/herdr/internal/llm"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/settings"
)

type Server struct {
	Auth     *Auth
	Store    *Store
	Executor Executor
	LLM      *llm.Store
	Settings *settings.Store
	Gateway  *llm.Gateway
	Chat     *Chat
	Sessions *Sessions
	Waker    *Waker
	Pipeline Runner

	Forecast *ForecastRouter
	Market   MarketData
	// CommitteeCap bounds how many committee runs external agents may start per day.
	CommitteeCap redisx.RateLimiter
	// One passphrase: a successful login also unlocks the executor wallet so the desk never asks twice.
	UnlockWallet func(ctx context.Context, passphrase string) error
	// ProposeAsHuman sends manager orders to the gate as the human; nil falls back to MCP.
	ProposeAsHuman func(ctx context.Context, a svc.Action) (svc.ProposeResult, error)
	gate           runGate
}

func (s *Server) Register(mux *http.ServeMux) {
	routes := http.NewServeMux()
	routes.HandleFunc("GET /auth/status", s.authStatus)
	routes.HandleFunc("POST /auth/setup", s.setup)
	routes.HandleFunc("POST /auth/login", s.login)
	routes.HandleFunc("POST /auth/logout", s.logout)
	routes.HandleFunc("GET /auth/check", s.authCheck)
	routes.HandleFunc("POST /chat", s.chat)
	routes.HandleFunc("GET /sessions", s.sessions)
	routes.HandleFunc("GET /sessions/{id}/messages", s.messages)
	routes.HandleFunc("GET /decisions", s.decisions)
	routes.HandleFunc("GET /decisions/{id}", s.decision)
	routes.HandleFunc("POST /decisions/{id}/execute", humanOnly(s.execute))
	routes.HandleFunc("POST /trigger", s.trigger)
	routes.HandleFunc("POST /strategies/draft", humanOnly(s.draftStrategy))
	routes.HandleFunc("GET /inbox", s.inbox)
	routes.HandleFunc("POST /inbox/{event_id}/ack", s.ack)
	routes.HandleFunc("GET /llm/usage", s.usage)
	routes.HandleFunc("GET /llm/connections", humanOnly(s.connections))
	routes.HandleFunc("POST /llm/connections", humanOnly(s.createConnection))
	routes.HandleFunc("DELETE /llm/connections/{id}", humanOnly(s.deleteConnection))
	routes.HandleFunc("POST /llm/connections/{id}/test", humanOnly(s.testConnection))
	routes.HandleFunc("POST /llm/models", humanOnly(s.listModels))
	routes.HandleFunc("GET /llm/embedding", humanOnly(s.embedding))
	routes.HandleFunc("PUT /llm/embedding", humanOnly(s.setEmbedding))
	routes.HandleFunc("GET /llm/roles", humanOnly(s.roles))
	routes.HandleFunc("POST /llm/roles", humanOnly(s.setRole))
	routes.HandleFunc("GET /agent-tokens", humanOnly(s.tokens))
	routes.HandleFunc("POST /agent-tokens", humanOnly(s.createToken))
	routes.HandleFunc("DELETE /agent-tokens/{id}", humanOnly(s.revokeToken))
	routes.HandleFunc("GET /forecast/latest", s.forecastLatest)
	routes.HandleFunc("GET /forecast/settings", humanOnly(s.forecastSettings))
	routes.HandleFunc("PUT /forecast/settings", humanOnly(s.updateForecastSettings))
	routes.HandleFunc("POST /forecast/settings/test", humanOnly(s.testForecast))
	mux.Handle("/", s.withPrincipal(routes))
}

// CHAT_PING_EVERY keeps idle proxies (the Next dev rewrite proxy cuts at 30s) from dropping a stream while the committee runs.
const CHAT_PING_EVERY = 15 * time.Second

type chatRequest struct {
	SessionID string `json:"session_id"`
	Message   string `json:"message"`
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	var req chatRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Message == "" {
		writeError(w, http.StatusBadRequest, "message_required", "message is required")
		return
	}
	stream := &sseWriter{w: w}
	stop := stream.keepAlive(CHAT_PING_EVERY)
	err := s.Chat.Turn(r.Context(), req.SessionID, req.Message, stream.send)
	stop()
	if err == nil || stream.started {
		return
	}
	switch {
	case errors.Is(err, llm.ErrNotConfigured):
		writeError(w, http.StatusConflict, "llm_not_configured", "no LLM is configured; add a connection in Settings or use your own agent")
	case errors.Is(err, session.ErrNotFound):
		writeError(w, http.StatusNotFound, "session_not_found", err.Error())
	default:
		writeErr(w, err)
	}
}

// sseWriter defers headers to the first event so pre-stream failures can still be JSON errors.
type sseWriter struct {
	mu      sync.Mutex
	w       http.ResponseWriter
	started bool
}

// keepAlive pings until stop returns; stop waits so nothing writes after the handler is done.
func (s *sseWriter) keepAlive(every time.Duration) (stop func()) {
	ticker, done := time.NewTicker(every), make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				s.ping()
			}
		}
	})
	return func() { ticker.Stop(); close(done); wg.Wait() }
}

func (s *sseWriter) ping() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		s.write(": ping\n\n")
	}
}

func (s *sseWriter) send(ev ChatEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		s.w.Header().Set("content-type", "text/event-stream")
		s.w.Header().Set("cache-control", "no-cache")
		s.w.WriteHeader(http.StatusOK)
		s.started = true
	}
	data, _ := json.Marshal(ev.Data)
	s.write(fmt.Sprintf("event: %s\ndata: %s\n\n", ev.Type, data))
}

func (s *sseWriter) write(frame string) {
	_, _ = fmt.Fprint(s.w, frame)
	if f, ok := s.w.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *Server) messages(w http.ResponseWriter, r *http.Request) {
	msgs, err := s.Sessions.Messages(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": orEmptySlice(msgs)})
}

func (s *Server) sessions(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.Sessions.Recent(r.Context(), limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": orEmptySlice(list)})
}

func (s *Server) decisions(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.Store.ListDecisions(r.Context(), r.URL.Query().Get("asset"), limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"decisions": orEmptySlice(list)})
}

func (s *Server) decision(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	d, err := s.Store.Decision(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

type triggerRequest struct {
	EventID    int64  `json:"event_id"`
	Asset      string `json:"asset"`
	Kind       string `json:"kind"`
	SkipFilter bool   `json:"skip_filter"`
	Act        bool   `json:"act"`
	AsOf       string `json:"as_of"`
}

// trigger replays one stored event through the wake path, or (humans only) runs the committee on an asset.
func (s *Server) trigger(w http.ResponseWriter, r *http.Request) {
	var req triggerRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.EventID == 0 && req.Asset != "" {
		humanOnly(func(w http.ResponseWriter, r *http.Request) { s.triggerAsset(w, r, req) })(w, r)
		return
	}
	e, err := s.Store.Event(r.Context(), req.EventID)
	if err == nil {
		_, err = Wakeable(e)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	run := func(ctx context.Context) error { _, err := s.Waker.Trigger(ctx, e, req.SkipFilter); return err }
	if s.runAsync(w, r, parsePayload(e.Payload).Asset, run) {
		writeJSON(w, http.StatusAccepted, map[string]any{"accepted": true, "event_id": e.ID})
	}
}

func (s *Server) triggerAsset(w http.ResponseWriter, r *http.Request, req triggerRequest) {
	if req.Kind != "" && req.Kind != KindCrypto && req.Kind != KindStock {
		writeError(w, http.StatusBadRequest, "invalid_kind", "kind must be crypto or stock")
		return
	}
	asOf, err := parseAsOf(req.AsOf)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_as_of", err.Error())
		return
	}
	pipelineReq := Request{Asset: req.Asset, Kind: req.Kind, Source: SOURCE_USER, SkipFilter: req.SkipFilter, Act: req.Act, Fresh: true, AsOf: asOf}
	run := func(ctx context.Context) error { _, err := s.Pipeline.Run(ctx, pipelineReq); return err }
	if s.runAsync(w, r, req.Asset, run) {
		writeJSON(w, http.StatusAccepted, map[string]any{"accepted": true, "asset": req.Asset, "replay": !asOf.IsZero()})
	}
}

// parseAsOf accepts an RFC 3339 instant in the past; empty means a live run.
func parseAsOf(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, errors.New("as_of must be RFC 3339, e.g. 2026-11-21T06:00:00Z")
	}
	if !t.Before(time.Now()) {
		return time.Time{}, errors.New("as_of must be in the past")
	}
	return t.UTC(), nil
}

// runAsync holds the asset's gate slot for the whole run without blocking the caller.
func (s *Server) runAsync(w http.ResponseWriter, r *http.Request, asset string, run func(context.Context) error) bool {
	done, err := s.admit(r, asset)
	if err != nil {
		writeErr(w, err)
		return false
	}
	go func(ctx context.Context) {
		defer done()
		ctx, cancel := context.WithTimeout(ctx, TRIGGER_TIMEOUT)
		defer cancel()
		if err := run(ctx); err != nil {
			slog.Warn("trigger: run", "asset", asset, "err", err)
		}
	}(context.WithoutCancel(r.Context()))
	return true
}

func (s *Server) admit(r *http.Request, asset string) (func(), error) {
	if _, isAgent := r.Context().Value(agentClientKey).(string); isAgent {
		allowed, err := s.CommitteeCap.Allow(r.Context())
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, ErrCommitteeCap
		}
	}
	return s.gate.start(asset)
}

func (s *Server) inbox(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.Inbox(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": orEmptySlice(items)})
}

func (s *Server) ack(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "event_id")
	if !ok {
		return
	}
	if err := s.Store.AckInbox(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"acked": id})
}

func (s *Server) usage(w http.ResponseWriter, r *http.Request) {
	day := time.Now().UTC()
	if raw := r.URL.Query().Get("day"); raw != "" {
		parsed, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_day", "day must be YYYY-MM-DD")
			return
		}
		day = parsed
	}
	rows, err := s.LLM.Usage(r.Context(), day)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": orEmptySlice(rows)})
}

func orEmptySlice[T any](xs []T) []T {
	if xs == nil {
		return []T{}
	}
	return xs
}

// execute is the only path from a chat verdict to a trade: a human clicks Execute on the card.
func (s *Server) execute(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		SkipRisk bool `json:"skip_risk"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, MAX_REQUEST_BYTES)).Decode(&body)
	action, err := s.Store.ClaimExecution(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	propose := s.Executor.Propose
	if (action.Source == SOURCE_USER || body.SkipRisk) && s.ProposeAsHuman != nil {
		propose = s.ProposeAsHuman
	}
	action.DecisionID, action.Source, action.SkipRisk = id, SOURCE_USER, body.SkipRisk
	res, err := propose(r.Context(), action)
	if err != nil {
		risk, _ := json.Marshal(map[string]string{"error": err.Error()})
		_ = s.Store.SetRiskResult(r.Context(), id, risk)
		writeError(w, http.StatusBadGateway, "executor_unavailable", err.Error())
		return
	}
	risk, _ := json.Marshal(res)
	_ = s.Store.SetRiskResult(r.Context(), id, risk)
	writeJSON(w, http.StatusOK, map[string]any{"decision_id": id, "proposal": res})
}
