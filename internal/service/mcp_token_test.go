package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/snehendu098/herdr/internal/config"
)

func envOf(vars map[string]string) *config.Env {
	return config.New(func(k string) (string, bool) { v, ok := vars[k]; return v, ok })
}

func TestMCPTokenPrefersEnvThenKeyVolume(t *testing.T) {
	file := filepath.Join(t.TempDir(), "mcp.token")
	if got := MCPToken(envOf(map[string]string{"HERDR_MCP_TOKEN_FILE": file})); got != "" {
		t.Fatalf("missing file must disable mcp, got %q", got)
	}
	if err := os.WriteFile(file, []byte("from-volume\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if got := MCPToken(envOf(map[string]string{"HERDR_MCP_TOKEN_FILE": file})); got != "from-volume" {
		t.Fatalf("got %q", got)
	}
	if got := MCPToken(envOf(map[string]string{"HERDR_MCP_TOKEN_FILE": file, "EXECUTOR_MCP_TOKEN": "from-env"})); got != "from-env" {
		t.Fatalf("got %q", got)
	}
}
