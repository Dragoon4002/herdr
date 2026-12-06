package marketdata

import (
	"context"
	"fmt"
	"net/http"

	"github.com/snehendu098/herdr/internal/sodax"
)

// SodaxSource builds a client per call so a key changed during onboarding applies immediately.
type SodaxSource struct {
	BaseURL string
	HTTP    *http.Client
	Key     Setting
}

func (s SodaxSource) Client(ctx context.Context) (*sodax.Client, error) {
	key, err := s.Key(ctx)
	if err != nil {
		return nil, fmt.Errorf("sodax key setting: %w", err)
	}
	return &sodax.Client{BaseURL: s.BaseURL, APIKey: key, HTTP: s.HTTP}, nil
}

func (s SodaxSource) HederaTokens(ctx context.Context) ([]sodax.Token, error) {
	client, err := s.Client(ctx)
	if err != nil {
		return nil, err
	}
	return client.HederaTokens(ctx)
}

func (s SodaxSource) Quote(ctx context.Context, srcAddress, dstAddress, amount string) (string, error) {
	client, err := s.Client(ctx)
	if err != nil {
		return "", err
	}
	return client.Quote(ctx, srcAddress, dstAddress, amount)
}
