package llm

import (
	"context"
	"fmt"
)

const (
	GROQ_BASE_URL    = "https://api.groq.com/openai/v1"
	GROQ_MODEL       = "qwen/qwen3.8-27b"
	GROQ_CONCURRENCY = 3
)

// BootstrapGroq seeds a Groq connection from env on a fresh install only; an untouched id sequence means no connection ever existed.
func (s *Store) BootstrapGroq(ctx context.Context, apiKey string) (bool, error) {
	if apiKey == "" {
		return false, nil
	}
	var used bool
	if err := s.pool.QueryRow(ctx, `SELECT is_called FROM agent.llm_connections_id_seq`).Scan(&used); err != nil || used {
		return false, err
	}
	id, err := s.CreateConnection(ctx, Connection{Name: "Groq", Type: TypeOpenAI, BaseURL: GROQ_BASE_URL, APIKey: apiKey,
		ExtraParams: map[string]any{"reasoning_format": "hidden"}, MaxConcurrency: GROQ_CONCURRENCY})
	if err != nil {
		return false, err
	}
	if err := s.SetRole(ctx, DEFAULT_ROLE, id, GROQ_MODEL); err != nil {
		return false, fmt.Errorf("llm: bootstrap groq: %w", err)
	}
	return true, nil
}
