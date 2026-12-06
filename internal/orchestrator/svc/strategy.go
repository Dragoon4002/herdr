package svc

import (
	"context"
	"encoding/json"
	"net/url"
)

type ValidationError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

type Validation struct {
	Valid  bool              `json:"valid"`
	Errors []ValidationError `json:"errors"`
}

type Strategy struct{ client }

func NewStrategy(base string) *Strategy { return &Strategy{newClient(base)} }

func (s *Strategy) Validate(ctx context.Context, spec json.RawMessage) (Validation, error) {
	var out Validation
	err := s.post(ctx, "/strategies/validate", map[string]any{"kind": "spec", "spec": spec}, &out)
	return out, err
}

func (s *Strategy) Get(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	var out json.RawMessage
	err := s.get(ctx, path, query, &out)
	return out, err
}

func (s *Strategy) Post(ctx context.Context, path string, body any) (json.RawMessage, error) {
	var out json.RawMessage
	err := s.post(ctx, path, body, &out)
	return out, err
}

func (s *Strategy) Delete(ctx context.Context, path string) error {
	req, err := newDelete(ctx, s.base+path)
	if err != nil {
		return err
	}
	return s.do(req, nil)
}
