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
	key    func(context.Context) (string, error)
}

// key is read per call so a key rotated in the vault applies without restart.
func NewEmbedder(baseURL, model string, key func(context.Context) (string, error)) *Embedder {
	client := openai.NewClient(option.WithBaseURL(baseURL), option.WithMaxRetries(MAX_RETRIES))
	return &Embedder{client: client, model: model, key: key}
}

func (e *Embedder) auth(ctx context.Context) (option.RequestOption, error) {
	key, err := e.key(ctx)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return option.WithHeaderDel("authorization"), nil
	}
	return option.WithAPIKey(key), nil
}

func (e *Embedder) Embed(ctx context.Context, text string) ([]float32, error) {
	auth, err := e.auth(ctx)
	if err != nil {
		return nil, err
	}
	res, err := e.client.Embeddings.New(ctx, openai.EmbeddingNewParams{
		Model: e.model, Input: openai.EmbeddingNewParamsInputUnion{OfString: openai.String(text)},
	}, auth)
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
