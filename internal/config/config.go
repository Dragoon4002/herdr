package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

type Env struct {
	lookup func(string) (string, bool)
	errs   []error
}

func New(lookup func(string) (string, bool)) *Env { return &Env{lookup: lookup} }

func FromOS() *Env { return New(os.LookupEnv) }

func (e *Env) Err() error { return errors.Join(e.errs...) }

func (e *Env) String(key, fallback string) string {
	if v, ok := e.get(key); ok {
		return v
	}
	return fallback
}

func (e *Env) Required(key string) string {
	v, ok := e.get(key)
	if !ok {
		e.errs = append(e.errs, fmt.Errorf("config: %s is required", key))
	}
	return v
}

func (e *Env) FirstOf(keys ...string) string {
	for _, key := range keys {
		if v, ok := e.get(key); ok {
			return v
		}
	}
	return ""
}

func (e *Env) Int(key string, fallback int) int {
	return parse(e, key, fallback, strconv.Atoi)
}

func (e *Env) Bool(key string, fallback bool) bool {
	return parse(e, key, fallback, strconv.ParseBool)
}

func (e *Env) Duration(key string, fallback time.Duration) time.Duration {
	return parse(e, key, fallback, time.ParseDuration)
}

func (e *Env) get(key string) (string, bool) {
	v, ok := e.lookup(key)
	return v, ok && v != ""
}

func parse[T any](e *Env, key string, fallback T, convert func(string) (T, error)) T {
	raw, ok := e.get(key)
	if !ok {
		return fallback
	}
	v, err := convert(raw)
	if err != nil {
		e.errs = append(e.errs, fmt.Errorf("config: %s=%q: %w", key, raw, err))
		return fallback
	}
	return v
}
