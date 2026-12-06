package llm

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	ANTHROPIC_BASE_URL = "https://api.anthropic.com"
	ANTHROPIC_VERSION  = "2023-06-01"
	// Anthropic pages model lists; its max page size covers the whole catalogue in one call.
	ANTHROPIC_MODELS_PATH = "/v1/models?limit=1000"
	OPENAI_MODELS_PATH    = "/models"
	MODELS_TIMEOUT        = 10 * time.Second
	// OpenRouter's full catalogue is a few MB; anything bigger is not a model list.
	MAX_MODELS_BODY = 16 << 20
)

var (
	ErrKeyRejected = errors.New("llm: provider rejected the api key")
	ErrUnknownType = errors.New("llm: unknown connection type")
)

type Model struct {
	ID string `json:"id"`
}

func ListModels(ctx context.Context, c Connection) ([]Model, error) {
	req, err := modelsRequest(ctx, c)
	if err != nil {
		return nil, err
	}
	client, err := httpClient(Connection{TLSMode: c.TLSMode, CAPEM: c.CAPEM, Timeout: MODELS_TIMEOUT})
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: list models: %v", ErrUnavailable, err)
	}
	defer res.Body.Close()
	return decodeModels(res)
}

func modelsRequest(ctx context.Context, c Connection) (*http.Request, error) {
	base := strings.TrimRight(c.BaseURL, "/")
	var url string
	switch c.Type {
	case TypeOpenAI:
		url = base + OPENAI_MODELS_PATH
	case TypeAnthropic:
		url = strings.TrimSuffix(cmp.Or(base, ANTHROPIC_BASE_URL), "/v1") + ANTHROPIC_MODELS_PATH
	default:
		return nil, fmt.Errorf("%w %q", ErrUnknownType, c.Type)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("llm: models url: %w", err)
	}
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	setAuth(req, c)
	return req, nil
}

func setAuth(req *http.Request, c Connection) {
	if c.APIKey == "" {
		return
	}
	if c.Type == TypeAnthropic {
		req.Header.Set("x-api-key", c.APIKey)
		req.Header.Set("anthropic-version", ANTHROPIC_VERSION)
		return
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
}

func decodeModels(res *http.Response) ([]Model, error) {
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, ErrKeyRejected
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%w: list models: status %d", ErrUnavailable, res.StatusCode)
	}
	var body struct {
		Data []Model `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, MAX_MODELS_BODY)).Decode(&body); err != nil {
		return nil, fmt.Errorf("%w: list models: %v", ErrUnavailable, err)
	}
	slices.SortFunc(body.Data, func(a, b Model) int { return cmp.Compare(a.ID, b.ID) })
	return body.Data, nil
}
