package orchestrator

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/snehendu098/herdr/internal/events"
)

var errUnauthenticated = errors.New("orchestrator: no valid session or agent token")

type authRequest struct {
	Passphrase string `json:"passphrase"`
	SetupCode  string `json:"setup_code"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	s.startSession(w, r, func(ctx context.Context, req authRequest) (string, error) {
		return s.Auth.Login(ctx, clientIP(r), req.Passphrase)
	})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	s.startSession(w, r, func(ctx context.Context, req authRequest) (string, error) {
		return s.Auth.Setup(ctx, req.Passphrase, req.SetupCode)
	})
}

// clientIP trusts the first X-Forwarded-For hop because Caddy overwrites client-sent values.
func clientIP(r *http.Request) string {
	first, _, _ := strings.Cut(r.Header.Get("X-Forwarded-For"), ",")
	if ip := strings.TrimSpace(first); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) authStatus(w http.ResponseWriter, r *http.Request) {
	set, err := s.Auth.IsSetUp(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"passphrase_set": set, "setup_required": !set})
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, open func(context.Context, authRequest) (string, error)) {
	var body authRequest
	if !decodeBody(w, r, &body) {
		return
	}
	session, err := open(r.Context(), body)
	if err != nil {
		writeLoginError(w, err)
		return
	}
	s.unlockWallet(r.Context(), body.Passphrase)
	http.SetCookie(w, sessionCookieFor(r, session, int(SESSION_TTL.Seconds())))
	w.WriteHeader(http.StatusNoContent)
}

// Best effort: a wallet that fails to unlock still shows its own unlock prompt.
func (s *Server) unlockWallet(ctx context.Context, passphrase string) {
	if s.UnlockWallet == nil {
		return
	}
	if err := s.UnlockWallet(ctx, passphrase); err != nil {
		slog.Warn("login: wallet unlock failed", "err", err)
	}
}

func writeLoginError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrLoginRateLimited):
		writeError(w, http.StatusTooManyRequests, "rate_limited", err.Error())
	case errors.Is(err, ErrBadPassphrase):
		writeError(w, http.StatusUnauthorized, "bad_passphrase", "wrong passphrase")
	case errors.Is(err, ErrSetupRequired):
		writeError(w, http.StatusConflict, "setup_required", err.Error())
	case errors.Is(err, ErrBadSetupCode):
		writeError(w, http.StatusForbidden, "bad_setup_code", err.Error())
	case errors.Is(err, ErrAlreadySetUp):
		writeError(w, http.StatusConflict, "already_set_up", err.Error())
	case errors.Is(err, ErrWeakPassphrase):
		writeError(w, http.StatusBadRequest, "weak_passphrase", err.Error())
	default:
		writeErr(w, err)
	}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SESSION_COOKIE); err == nil {
		_ = s.Auth.Logout(r.Context(), c.Value)
	}
	http.SetCookie(w, sessionCookieFor(r, "", -1))
	w.WriteHeader(http.StatusNoContent)
}

func sessionCookieFor(r *http.Request, value string, maxAge int) *http.Cookie {
	secure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	return &http.Cookie{Name: SESSION_COOKIE, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode}
}

// authCheck is Caddy's forward_auth target; agent hits are logged here once for every service.
func (s *Server) authCheck(w http.ResponseWriter, r *http.Request) {
	principal, err := s.principalFor(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated", err.Error())
		return
	}
	if principal != PRINCIPAL_HUMAN {
		s.Store.Publish(r.Context(), events.AgentCall, map[string]any{
			"principal": principal, "method": r.Header.Get("X-Forwarded-Method"), "path": r.Header.Get("X-Forwarded-Uri"),
		})
	}
	w.Header().Set(PRINCIPAL_HEADER, principal)
	w.WriteHeader(http.StatusOK)
}

func (s *Server) principalFor(r *http.Request) (string, error) {
	if token := bearer(r); token != "" {
		id, err := s.Store.Authenticate(r.Context(), token)
		if err != nil {
			return "", errUnauthenticated
		}
		return PRINCIPAL_AGENT + strconv.FormatInt(id, 10), nil
	}
	if c, err := r.Cookie(SESSION_COOKIE); err == nil && s.Auth.Valid(r.Context(), c.Value) {
		return PRINCIPAL_HUMAN, nil
	}
	return "", errUnauthenticated
}
