package llm

import "testing"

func TestEmbedderCallsEmbeddingsEndpoint(t *testing.T) {
	s := newLLMServer(t, jsonReply(200, `{"object":"list","model":"nomic","data":[{"object":"embedding","index":0,"embedding":[0.1,0.2,0.3]}],"usage":{"prompt_tokens":3,"total_tokens":3}}`))
	e := NewEmbedder(s.URL, "", "nomic-embed-text")
	vec, err := e.Embed(t.Context(), "funding flipped negative")
	if err != nil || len(vec) != 3 || vec[2] != 0.3 {
		t.Fatalf("vec %v err %v", vec, err)
	}
	if s.body(0)["model"] != "nomic-embed-text" || s.body(0)["input"] != "funding flipped negative" {
		t.Fatalf("body %+v", s.body(0))
	}
}
