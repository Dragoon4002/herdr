package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/crypto"
)

func init() { envKey = bytes.Repeat([]byte{7}, 32) }

func TestSeal(t *testing.T) {
	env := map[string]string{"OPENAI_API_KEY": "sk-1", "X": ""}
	a, b := seal(env), seal(env)
	if bytes.Equal(a, b) {
		t.Fatal("nonce reuse")
	}
	if bytes.Contains(a, []byte("sk-1")) {
		t.Fatal("plaintext in ciphertext")
	}
	got, err := unseal(a)
	if err != nil || got["OPENAI_API_KEY"] != "sk-1" || len(got) != 2 {
		t.Fatal(got, err)
	}
	a[len(a)-1] ^= 1
	if _, err := unseal(a); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	if got, err := unseal(nil); err != nil || len(got) != 0 {
		t.Fatal("nil env", got, err)
	}
}

func TestMergeEnv(t *testing.T) {
	dev := map[string]string{"TOOL_KEY": "dev", "MODEL": "dev-model"}
	plat := map[string]string{"PAYCALL_SESSION_TOKEN": "tok"}
	got, err := mergeEnv(dev, map[string]string{"MODEL": "hirer-model", "GITHUB_TOKEN": "gh"}, []string{"MODEL", "GITHUB_TOKEN"}, plat)
	if err != nil || got["MODEL"] != "hirer-model" || got["TOOL_KEY"] != "dev" || got["GITHUB_TOKEN"] != "gh" || got["PAYCALL_SESSION_TOKEN"] != "tok" {
		t.Fatal(got, err)
	}
	for _, bad := range []map[string]string{
		{"TOOL_KEY": "steal"},          // dev key, not hirer-settable
		{"PAYCALL_SESSION_TOKEN": "x"}, // reserved
		{"bad-name": "x"},              // not an env name
	} {
		if _, err := mergeEnv(dev, bad, []string{"MODEL", "PAYCALL_SESSION_TOKEN", "bad-name"}, plat); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestLogin(t *testing.T) {
	key, _ := crypto.GenerateKey()
	addr := crypto.PubkeyToAddress(key.PublicKey)
	sign := func(msg string) []byte {
		sig, _ := crypto.Sign(accounts.TextHash([]byte(msg)), key)
		sig[64] += 27 // wallets return v = 27/28
		return sig
	}
	n := newNonce()
	if _, _, err := login(addr, n, sign("paycall:other")); err == nil {
		t.Fatal("wrong message accepted")
	}
	if _, _, err := login(addr, n, sign("paycall:"+n)); err == nil {
		t.Fatal("nonce reused after a failed attempt")
	}
	n = newNonce()
	other, _ := crypto.GenerateKey()
	if _, _, err := login(crypto.PubkeyToAddress(other.PublicKey), n, sign("paycall:"+n)); err == nil {
		t.Fatal("address mismatch accepted")
	}
	n = newNonce()
	tok, _, err := login(addr, n, sign("paycall:"+n))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := whoami(tok); !ok || got != addr {
		t.Fatal("whoami", got, ok)
	}
	if _, ok := whoami("nope"); ok {
		t.Fatal("unknown token accepted")
	}
}

func TestProxy(t *testing.T) {
	var gotAuth, gotPath, gotQuery string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath, gotQuery = r.Header.Get("authorization"), r.URL.Path, r.URL.RawQuery
		if r.URL.Path == cardPath {
			json.NewEncoder(w).Encode(map[string]any{"name": "a", "url": "http://localhost:8080/a2a",
				"supportedInterfaces": []any{map[string]any{"url": "http://0.0.0.0:8080/a2a/jsonrpc", "protocolBinding": "JSONRPC"}}})
			return
		}
		io.WriteString(w, "ok")
	}))
	defer backend.Close()
	target, _ := url.Parse(backend.URL)
	gw := "https://runner.example/sessions/7/a2a"

	req := httptest.NewRequest("POST", "/sessions/7/a2a/a2a/jsonrpc?token=hirer-secret&x=1", nil)
	req.Header.Set("authorization", "Bearer hirer-secret")
	rec := httptest.NewRecorder()
	proxy(target, "/a2a/jsonrpc", "session-tok", gw).ServeHTTP(rec, req)
	if gotAuth != "Bearer session-tok" || gotPath != "/a2a/jsonrpc" || gotQuery != "x=1" || rec.Body.String() != "ok" {
		t.Fatalf("auth %q path %q query %q body %q", gotAuth, gotPath, gotQuery, rec.Body)
	}

	rec = httptest.NewRecorder()
	proxy(target, cardPath, "session-tok", gw).ServeHTTP(rec, httptest.NewRequest("GET", "/sessions/7/a2a"+cardPath, nil))
	var card struct {
		URL                 string
		SupportedInterfaces []struct{ URL string }
	}
	json.Unmarshal(rec.Body.Bytes(), &card)
	if card.URL != gw+"/a2a" || card.SupportedInterfaces[0].URL != gw+"/a2a/jsonrpc" {
		t.Fatalf("card not rewritten: %s", rec.Body)
	}
}

type fakeSandbox struct{ services, deleted []string }

func (f *fakeSandbox) Create(context.Context, string) error { return nil }
func (f *fakeSandbox) Get(_ context.Context, n string) (string, string, error) {
	if slices.Contains(f.services, n) {
		return "RUNNING", "https://" + n, nil
	}
	return "", "", nil
}
func (f *fakeSandbox) Deploy(context.Context, string, string, map[string]string) error { return nil }
func (f *fakeSandbox) Delete(_ context.Context, n string) error {
	f.deleted = append(f.deleted, n)
	return nil
}
func (f *fakeSandbox) List(context.Context) ([]string, error) { return f.services, nil }
func (f *fakeSandbox) Image(_ context.Context, _, image string) (string, error) {
	return image, nil
}

func TestReconcile(t *testing.T) {
	f := &fakeSandbox{services: []string{"paycall-s1", "paycall-s2", "paycall-s3", "paycall-s9"}}
	resume, halt, err := reconcile(context.Background(), f, []live{
		{1, "running"},      // healthy: untouched
		{2, "provisioning"}, // resume
		{3, "stopping"},     // finish the stop
		{4, "running"},      // service vanished: stop + close billing
		{5, "provisioning"}, // not created yet: resume
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(resume, []int64{2, 5}) || !slices.Equal(halt, []int64{3, 4}) || !slices.Equal(f.deleted, []string{"paycall-s9"}) {
		t.Fatalf("resume %v halt %v deleted %v", resume, halt, f.deleted)
	}
}
