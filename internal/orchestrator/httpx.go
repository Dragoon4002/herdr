package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/snehendu098/herdr/internal/events"
)

const MAX_REQUEST_BYTES = 1 << 20

type ctxKey string

const agentClientKey ctxKey = "agent_client"

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	err := json.NewDecoder(io.LimitReader(r.Body, MAX_REQUEST_BYTES)).Decode(v)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", fmt.Sprintf("%s must be an integer", name))
		return 0, false
	}
	return id, true
}

func bearer(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(token)
}

// withAgentAuth lets agent tokens through (logged as agent.call) and rejects unknown bearers.
func (s *Server) withAgentAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearer(r)
		if token == "" {
			next.ServeHTTP(w, r)
			return
		}
		client, err := s.Store.Authenticate(r.Context(), token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid_token", "agent token unknown or revoked")
			return
		}
		s.Store.Publish(r.Context(), events.AgentCall, map[string]any{"client": client, "method": r.Method, "path": r.URL.Path})
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), agentClientKey, client)))
	})
}

// humanOnly blocks agent-token callers: secrets, approvals and tokens are dashboard-only.
func humanOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, isAgent := r.Context().Value(agentClientKey).(string); isAgent {
			writeError(w, http.StatusForbidden, "human_only", "this action is only available in the dashboard")
			return
		}
		next(w, r)
	}
}

func agentSource(r *http.Request) string {
	if client, ok := r.Context().Value(agentClientKey).(string); ok {
		return "agent:" + client
	}
	return SOURCE_USER
}

func statusFor(err error) (int, string) {
	switch {
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound, "not_found"
	case errors.Is(err, ErrInvalidSettings):
		return http.StatusBadRequest, "invalid_settings"
	}
	return http.StatusInternalServerError, "internal"
}

func writeErr(w http.ResponseWriter, err error) {
	status, code := statusFor(err)
	writeError(w, status, code, err.Error())
}
