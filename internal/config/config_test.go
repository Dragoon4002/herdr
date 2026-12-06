package config

import (
	"strings"
	"testing"
	"time"
)

func envOf(vars map[string]string) *Env {
	return New(func(key string) (string, bool) {
		v, ok := vars[key]
		return v, ok
	})
}

func TestDefaultsAndValues(t *testing.T) {
	env := envOf(map[string]string{"PORT": "9000", "TIMEOUT": "3s", "NAME": "herdr"})

	if got := env.String("NAME", "x"); got != "herdr" {
		t.Errorf("String = %q", got)
	}
	if got := env.String("MISSING", "fallback"); got != "fallback" {
		t.Errorf("default = %q", got)
	}
	if got := env.Int("PORT", 1); got != 9000 {
		t.Errorf("Int = %d", got)
	}
	if got := env.Duration("TIMEOUT", time.Second); got != 3*time.Second {
		t.Errorf("Duration = %v", got)
	}
	if got := env.Bool("MISSING_BOOL", true); !got {
		t.Error("Bool default")
	}
	if err := env.Err(); err != nil {
		t.Fatalf("Err = %v", err)
	}
}

func TestFirstOfAliases(t *testing.T) {
	env := envOf(map[string]string{"SODAX_API": "k"})
	if got := env.FirstOf("SODAX_API_KEY", "SODAX_API"); got != "k" {
		t.Errorf("FirstOf = %q", got)
	}
}

func TestCollectsAllErrors(t *testing.T) {
	env := envOf(map[string]string{"PORT": "abc", "TIMEOUT": "soon"})
	env.Required("DATABASE_URL")
	env.Int("PORT", 0)
	env.Duration("TIMEOUT", 0)

	err := env.Err()
	if err == nil {
		t.Fatal("want error")
	}
	for _, key := range []string{"DATABASE_URL", "PORT", "TIMEOUT"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error missing %s: %v", key, err)
		}
	}
}

func TestEmptyCountsAsMissing(t *testing.T) {
	env := envOf(map[string]string{"DATABASE_URL": ""})
	env.Required("DATABASE_URL")
	if env.Err() == nil {
		t.Fatal("empty required value must fail")
	}
}
