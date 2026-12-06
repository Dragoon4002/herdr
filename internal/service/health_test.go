package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthOK(t *testing.T) {
	handler := HealthHandler("executor", map[string]Check{"postgres": func(context.Context) error { return nil }})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusOK || body["service"] != "executor" || body["status"] != "ok" {
		t.Fatalf("code %d body %v", rec.Code, body)
	}
}

func TestHealthDegradedNamesFailingCheck(t *testing.T) {
	handler := HealthHandler("strategy", map[string]Check{
		"postgres": func(context.Context) error { return nil },
		"redis":    func(context.Context) error { return errors.New("connection refused") },
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	var body struct {
		Status string            `json:"status"`
		Checks map[string]string `json:"checks"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusServiceUnavailable || body.Status != "degraded" || body.Checks["redis"] != "connection refused" || body.Checks["postgres"] != "ok" {
		t.Fatalf("code %d body %+v", rec.Code, body)
	}
}
