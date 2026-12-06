package llm

import (
	"context"
	"errors"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

var errNoEmbedding = errors.New("llm: embeddings response empty")

// Embedder talks to any OpenAI-compatible /embeddings endpoint (Ollama, vLLM, OpenAI…).
type Embedder struct {
	client openai.Client
	model  string
}

func NewEmbedder(baseURL, apiKey, model string) *Embedder {
	opts := []option.RequestOption{option.WithBaseURL(baseURL), option.WithAPIKey(apiKey), option.WithMaxRetries(MAX_RETRIES)}
	if apiKey == "" {
		opts = append(opts, option.WithHeaderDel("authorization"))
	}
	return &Embedder{client: openai.NewClient(opts...), model: model}
}

func (e *Embedder) Embed(ctx context.Context, text string) ([]float32, error) {
	res, err := e.client.Embeddings.New(ctx, openai.EmbeddingNewParams{
		Model: e.model, Input: openai.EmbeddingNewParamsInputUnion{OfString: openai.String(text)},
	})
	if err != nil {
		return nil, err
	}
	if len(res.Data) == 0 {
		return nil, errNoEmbedding
	}
	out := make([]float32, len(res.Data[0].Embedding))
	for i, v := range res.Data[0].Embedding {
		out[i] = float32(v)
	}
	return out, nil
}
