package service

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

const CHECK_TIMEOUT = 2 * time.Second

type Check func(context.Context) error

type healthReport struct {
	Service string            `json:"service"`
	Status  string            `json:"status"`
	Checks  map[string]string `json:"checks"`
}

func HealthHandler(name string, checks map[string]Check) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), CHECK_TIMEOUT)
		defer cancel()
		report := runChecks(ctx, name, checks)
		w.Header().Set("content-type", "application/json")
		if report.Status != "ok" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(report)
	})
}

func runChecks(ctx context.Context, name string, checks map[string]Check) healthReport {
	report := healthReport{Service: name, Status: "ok", Checks: map[string]string{}}
	for label, check := range checks {
		if err := check(ctx); err != nil {
			report.Status = "degraded"
			report.Checks[label] = err.Error()
			continue
		}
		report.Checks[label] = "ok"
	}
	return report
}
