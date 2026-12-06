package api

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

const (
	PRINCIPAL_HEADER = "X-Herdr-Principal"
	PRINCIPAL_HUMAN  = "human"
	HUMAN_ACTOR      = "user"
	SERVICE_ACTOR    = "service"
	MCP_SOURCE       = "agent:mcp"
	BEARER_PREFIX    = "Bearer "
)

var (
	agentPrincipal  = regexp.MustCompile(`^agent:[\w.-]+$`)
	serviceSource   = regexp.MustCompile(`^(committee|rule:[\w.-]+)$`)
	errForbidden    = errors.New("principal may not act as this source")
	errUnauthorized = errors.New("missing or invalid bearer token")
)

// Caddy strips client-sent principals, so the header is trusted; empty means an internal service call.
func principal(r *http.Request) (string, error) {
	p := r.Header.Get(PRINCIPAL_HEADER)
	if p == "" || p == PRINCIPAL_HUMAN || agentPrincipal.MatchString(p) {
		return p, nil
	}
	return "", fmt.Errorf("%w: bad principal", errForbidden)
}

func isHuman(r *http.Request) bool {
	return r.Header.Get(PRINCIPAL_HEADER) == PRINCIPAL_HUMAN
}

func human(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isHuman(r) {
			writeError(w, errHumanOnly)
			return
		}
		next(w, r)
	}
}

// Trade source is derived from the principal; only internal services may name committee or rule:*.
func tradeSource(r *http.Request, claimed string) (string, error) {
	p, err := principal(r)
	switch {
	case err != nil:
		return "", err
	case p == PRINCIPAL_HUMAN:
		return HUMAN_ACTOR, nil
	case p != "":
		return p, nil
	case serviceSource.MatchString(claimed):
		return claimed, nil
	}
	return "", fmt.Errorf("%w: %q", errForbidden, claimed)
}

func actor(r *http.Request, claimed string) string {
	p, err := principal(r)
	switch {
	case err != nil:
		return SERVICE_ACTOR
	case p == PRINCIPAL_HUMAN:
		return HUMAN_ACTOR
	case p != "":
		return p
	case claimed == "" || claimed == HUMAN_ACTOR:
		return SERVICE_ACTOR
	}
	return claimed
}

func bearer(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), BEARER_PREFIX)
		if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			writeError(w, errUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
