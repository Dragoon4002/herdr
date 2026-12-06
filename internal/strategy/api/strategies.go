package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/backtest"
	"github.com/snehendu098/herdr/internal/strategy/spec"
	"github.com/snehendu098/herdr/internal/strategy/strategies"
)

const (
	PAPER_TIMEOUT = 30 * time.Second
	MAX_NAME_LEN  = 100
	DAY           = 24 * time.Hour
)

type strategyInput struct {
	Name   string          `json:"name,omitempty"`
	Kind   string          `json:"kind"`
	Spec   json.RawMessage `json:"spec,omitempty"`
	Source string          `json:"source,omitempty"`
}

type paperStats struct {
	Days           int     `json:"days"`
	Trades         int     `json:"trades"`
	MaxDrawdownPct float64 `json:"max_drawdown_pct"`
	PnL            float64 `json:"pnl"`
}

type strategyView struct {
	strategies.Record
	Paper *paperStats `json:"paper"`
}

func (h *handler) parseStrategy(ctx context.Context, in strategyInput) (backtest.Strategy, []spec.FieldError, error) {
	switch in.Kind {
	case backtest.KindSpec:
		s, errs, err := spec.Validate(ctx, in.Spec, h.Catalog)
		for i := range errs {
			errs[i].Path = "/spec" + errs[i].Path
		}
		return backtest.Strategy{Kind: in.Kind, Spec: s}, errs, err
	case backtest.KindPython:
		s, errs, err := spec.ValidatePython(ctx, in.Spec, in.Source, h.Catalog)
		return backtest.Strategy{Kind: in.Kind, Spec: s, Source: in.Source}, errs, err
	}
	return backtest.Strategy{}, []spec.FieldError{{Path: "/kind", Message: "kind must be spec|python"}}, nil
}

// Returns ok=false after writing the error response.
func (h *handler) readStrategy(w http.ResponseWriter, r *http.Request, in strategyInput) (backtest.Strategy, bool) {
	st, errs, err := h.parseStrategy(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusBadGateway, "catalog_unavailable", err.Error())
		return st, false
	}
	if len(errs) > 0 {
		writeValidation(w, errs)
		return st, false
	}
	return st, true
}

func (h *handler) validateStrategy(w http.ResponseWriter, r *http.Request) {
	var in strategyInput
	if !decode(w, r, &in) {
		return
	}
	_, errs, err := h.parseStrategy(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusBadGateway, "catalog_unavailable", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": len(errs) == 0, "errors": append([]spec.FieldError{}, errs...)})
}

func (h *handler) createStrategy(w http.ResponseWriter, r *http.Request) {
	var in strategyInput
	if !decode(w, r, &in) {
		return
	}
	if in.Name == "" || len(in.Name) > MAX_NAME_LEN {
		writeValidation(w, []spec.FieldError{{Path: "/name", Message: "name is required (max 100 chars)"}})
		return
	}
	st, ok := h.readStrategy(w, r, in)
	if !ok {
		return
	}
	rec, err := h.strategies.Create(r.Context(), in.Name, st)
	if err != nil {
		writeInternal(w, err)
		return
	}
	h.Reload(r.Context())
	writeJSON(w, http.StatusCreated, rec)
}

func (h *handler) listStrategies(w http.ResponseWriter, r *http.Request) {
	recs, err := h.strategies.List(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"strategies": append([]strategies.Record{}, recs...)})
}

func (h *handler) getStrategy(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	rec, err := h.strategies.Get(r.Context(), id)
	if errors.Is(err, strategies.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "strategy not found")
		return
	}
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, strategyView{Record: rec, Paper: h.paper(r.Context(), rec)})
}

// Paper stats replay the strategy's signals through the SimExecutor since it was created.
func (h *handler) paper(ctx context.Context, rec strategies.Record) *paperStats {
	ctx, cancel := context.WithTimeout(ctx, PAPER_TIMEOUT)
	defer cancel()
	stats := &paperStats{Days: int(time.Since(rec.CreatedAt) / DAY)}
	rep, err := h.Engine.Run(ctx, rec.Strategy, rec.CreatedAt, time.Now())
	if err != nil {
		return stats
	}
	stats.Trades, stats.MaxDrawdownPct, stats.PnL = rep.Trades, rep.MaxDrawdownPct, rep.PnLPct
	return stats
}

func (h *handler) stopStrategy(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := h.strategies.Stop(r.Context(), id)
	if errors.Is(err, strategies.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "strategy not found")
		return
	}
	if err != nil {
		writeInternal(w, err)
		return
	}
	h.Reload(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": strategies.StatusStopped})
}
