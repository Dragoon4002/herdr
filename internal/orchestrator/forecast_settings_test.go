package orchestrator

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/snehendu098/herdr/internal/llm/llmtest"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

type forecastServer struct {
	*httptest.Server
	mu       sync.Mutex
	auth     []string
	config   svc.ForecastConfig
	requests []svc.ForecastRequest
}

func newForecastServer(t *testing.T) *forecastServer {
	f := &forecastServer{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		switch {
		case r.URL.Path == "/config":
			_ = json.NewDecoder(r.Body).Decode(&f.config)
			_, _ = io.WriteString(w, `{}`)
		case r.URL.Path == "/health":
			_, _ = io.WriteString(w, `{"status":"ok","device":"mps"}`)
		case r.Method == http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
		default:
			var req svc.ForecastRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			f.requests = append(f.requests, req)
			_, _ = io.WriteString(w, `{"p_up":0.77}`)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func candles(n int) []svc.Candle { return make([]svc.Candle, n) }

func TestForecastDefaultsToBuiltinEnvURL(t *testing.T) {
	_, pool := setupDB(t)
	fs := newForecastServer(t)
	r := NewForecastRouter(pool, llmtest.Secrets(t, pool), fs.URL, "")
	got, err := r.Run(t.Context(), svc.ForecastRequest{Asset: "HBAR", TF: "1h", Candles: candles(300)})
	if err != nil || got.PUp != 0.77 {
		t.Fatalf("got %+v err %v", got, err)
	}
	if req := fs.requests[0]; req.Paths != 30 || len(req.Candles) != 256 {
		t.Fatalf("balanced preset not applied: paths=%d candles=%d", req.Paths, len(req.Candles))
	}
	s, _ := r.Settings(t.Context())
	if s.Backend != BackendBuiltinCPU || s.Preset != PresetBalanced {
		t.Fatalf("settings %+v", s)
	}
}

func TestForecastRemoteStoresTokenEncryptedAndPushesConfig(t *testing.T) {
	_, pool := setupDB(t)
	remote := newForecastServer(t)
	r := NewForecastRouter(pool, llmtest.Secrets(t, pool), "http://unused", "")
	token := "gpu-secret"
	s, err := r.Update(t.Context(), ForecastUpdate{Backend: BackendRemote, URL: remote.URL, Token: &token, Preset: PresetFast, Watchlist: []string{"HBAR"}, TF: "1h"})
	if err != nil || !s.TokenSet || s.PushError != "" {
		t.Fatalf("settings %+v err %v", s, err)
	}
	if remote.config.Paths != 20 || remote.config.MaxContext != 128 || remote.auth[0] != "Bearer gpu-secret" {
		t.Fatalf("pushed %+v auth %v", remote.config, remote.auth)
	}
	llmtest.AssertNoPlaintext(t, pool, token)
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), token) {
		t.Fatalf("token returned: %s", raw)
	}

	restarted := NewForecastRouter(pool, llmtest.Secrets(t, pool), "http://unused", "")
	if _, err := restarted.Run(t.Context(), svc.ForecastRequest{Asset: "HBAR", TF: "1h", Candles: candles(10)}); err != nil {
		t.Fatal(err)
	}
	if last := remote.auth[len(remote.auth)-1]; last != "Bearer gpu-secret" {
		t.Fatalf("remote call auth %q", last)
	}
}

func TestForecastOffSkips(t *testing.T) {
	_, pool := setupDB(t)
	r := NewForecastRouter(pool, llmtest.Secrets(t, pool), "http://unused", "")
	if _, err := r.Update(t.Context(), ForecastUpdate{Backend: BackendOff}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(t.Context(), svc.ForecastRequest{Asset: "HBAR"}); !errors.Is(err, ErrForecastOff) {
		t.Fatalf("err %v", err)
	}
}

func TestForecastUpdateValidates(t *testing.T) {
	_, pool := setupDB(t)
	r := NewForecastRouter(pool, llmtest.Secrets(t, pool), "http://unused", "")
	for _, bad := range []ForecastUpdate{
		{Backend: "quantum"},
		{Backend: BackendRemote},
		{Backend: BackendBuiltinCPU, Preset: PresetCustom},
	} {
		if _, err := r.Update(t.Context(), bad); !errors.Is(err, ErrInvalidSettings) {
			t.Fatalf("%+v err %v", bad, err)
		}
	}
}

func TestForecastSettingsTestReportsDevice(t *testing.T) {
	_, pool := setupDB(t)
	fs := newForecastServer(t)
	r := NewForecastRouter(pool, llmtest.Secrets(t, pool), fs.URL, "")
	got := r.Test(t.Context(), "HBAR", candles(5))
	if !got.Reachable || got.Device != "mps" || got.PUp == nil || *got.PUp != 0.77 {
		t.Fatalf("test %+v", got)
	}
}

func TestBuiltinTokenNeverSentToUserURL(t *testing.T) {
	_, pool := setupDB(t)
	user := newForecastServer(t)
	r := NewForecastRouter(pool, llmtest.Secrets(t, pool), "http://unused", "builtin-secret")
	for _, backend := range []string{BackendRemote, BackendNative} {
		if _, err := r.Update(t.Context(), ForecastUpdate{Backend: backend, URL: user.URL}); err != nil {
			t.Fatal(err)
		}
	}
	for _, auth := range user.auth {
		if strings.Contains(auth, "builtin-secret") {
			t.Fatalf("builtin token leaked to user url: %q", auth)
		}
	}
}
