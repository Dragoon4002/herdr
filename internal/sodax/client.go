package sodax

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	DEFAULT_BASE_URL = "https://api.sodax.com"
	MAX_ERROR_BODY   = 4 << 10
)

var (
	ErrNoPath      = errors.New("sodax: no swap path")
	ErrSolver      = errors.New("sodax: solver error")
	ErrRateLimited = errors.New("sodax: rate limited")
	ErrBadRequest  = errors.New("sodax: bad request")
	ErrUnexpected  = errors.New("sodax: unexpected response")
)

type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	return c.do(ctx, http.MethodGet, path, nil, out)
}

func (c *Client) post(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, http.MethodPost, path, body, out)
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	req, err := c.newRequest(ctx, method, path, body)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("sodax: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return classify(resp)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%w: decode %s: %v", ErrUnexpected, path, err)
	}
	return nil
}

func (c *Client) newRequest(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("sodax: encode: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return nil, fmt.Errorf("sodax: request: %w", err)
	}
	req.Header.Set("content-type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("x-api-key", c.APIKey)
	}
	return req, nil
}

func classify(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, MAX_ERROR_BODY))
	detail := strings.TrimSpace(string(body))
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return ErrRateLimited
	case isQuoteFailure(resp.StatusCode) && strings.Contains(strings.ToLower(detail), "path"):
		return fmt.Errorf("%w: %s", ErrNoPath, detail)
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnprocessableEntity:
		return fmt.Errorf("%w: %s", ErrBadRequest, detail)
	case resp.StatusCode == http.StatusBadGateway:
		return fmt.Errorf("%w: %s", ErrSolver, detail)
	}
	return fmt.Errorf("%w: status %d: %s", ErrUnexpected, resp.StatusCode, detail)
}

// Mainnet reports quote failures as 422; 502 is the older solver form.
func isQuoteFailure(status int) bool {
	return status == http.StatusBadGateway || status == http.StatusUnprocessableEntity
}
