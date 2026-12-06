package llm

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func upstream(t *testing.T, wantPath string, check func(*http.Request) bool, status int, body string) string {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != wantPath || !check(r) {
			http.Error(w, "bad request", http.StatusTeapot)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestListModelsOpenAICompatibleSorted(t *testing.T) {
	url := upstream(t, "/v1/models", func(r *http.Request) bool { return r.Header.Get("Authorization") == "Bearer gsk_secret" },
		200, `{"object":"list","data":[{"id":"qwen/qwen3-32b"},{"id":"llama-3.3-70b"}]}`)
	got, err := ListModels(t.Context(), Connection{Type: TypeOpenAI, BaseURL: url + "/v1/", APIKey: "gsk_secret"})
	if want := []Model{{ID: "llama-3.3-70b"}, {ID: "qwen/qwen3-32b"}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("models %v err %v", got, err)
	}
}

func TestListModelsAnthropic(t *testing.T) {
	url := upstream(t, "/v1/models", func(r *http.Request) bool {
		return r.Header.Get("x-api-key") == "sk-ant" && r.Header.Get("anthropic-version") == ANTHROPIC_VERSION && r.Header.Get("Authorization") == ""
	}, 200, `{"data":[{"id":"claude-sonnet-4-5","type":"model"}],"has_more":false}`)
	got, err := ListModels(t.Context(), Connection{Type: TypeAnthropic, BaseURL: url, APIKey: "sk-ant"})
	if err != nil || len(got) != 1 || got[0].ID != "claude-sonnet-4-5" {
		t.Fatalf("models %v err %v", got, err)
	}
}

func TestListModelsTypedErrors(t *testing.T) {
	rejected := upstream(t, "/models", func(*http.Request) bool { return true }, 401, `{"error":"bad key"}`)
	if _, err := ListModels(t.Context(), Connection{Type: TypeOpenAI, BaseURL: rejected, APIKey: "nope"}); !errors.Is(err, ErrKeyRejected) {
		t.Fatalf("401 err = %v", err)
	}
	down := upstream(t, "/models", func(*http.Request) bool { return true }, 500, `oops`)
	if _, err := ListModels(t.Context(), Connection{Type: TypeOpenAI, BaseURL: down}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("500 err = %v", err)
	}
	if _, err := ListModels(t.Context(), Connection{Type: "grpc"}); !errors.Is(err, ErrUnknownType) {
		t.Fatalf("type err = %v", err)
	}
}
