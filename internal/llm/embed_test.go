package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

const embedReply = `{"object":"list","model":"nomic","data":[{"object":"embedding","index":0,"embedding":[0.1,0.2,0.3]}],"usage":{"prompt_tokens":3,"total_tokens":3}}`

func staticKey(key string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return key, nil }
}

func TestEmbedderCallsEmbeddingsEndpoint(t *testing.T) {
	s := newLLMServer(t, jsonReply(200, embedReply))
	e := NewEmbedder(s.URL, "nomic-embed-text", staticKey(""))
	vec, err := e.Embed(t.Context(), "funding flipped negative")
	if err != nil || len(vec) != 3 || vec[2] != 0.3 {
		t.Fatalf("vec %v err %v", vec, err)
	}
	if s.body(0)["model"] != "nomic-embed-text" || s.body(0)["input"] != "funding flipped negative" {
		t.Fatalf("body %+v", s.body(0))
	}
}

func TestEmbedderReadsKeyPerCall(t *testing.T) {
	var auths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auths = append(auths, r.Header.Get("Authorization"))
		w.Header().Set("content-type", "application/json")
		_, _ = io.WriteString(w, embedReply)
	}))
	t.Cleanup(srv.Close)
	key := ""
	e := NewEmbedder(srv.URL, "m", func(context.Context) (string, error) { return key, nil })
	for _, k := range []string{"", "rotated-key"} {
		key = k
		if _, err := e.Embed(t.Context(), "x"); err != nil {
			t.Fatal(err)
		}
	}
	if auths[0] != "" || auths[1] != "Bearer rotated-key" {
		t.Fatalf("authorization headers %q", auths)
	}
}
