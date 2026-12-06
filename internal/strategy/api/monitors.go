package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/monitor"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

const DEFAULT_COOLDOWN = 15 * time.Minute

type monitorInput struct {
	Condition monitor.Condition `json:"condition"`
	Action    json.RawMessage   `json:"action"`
	Cooldown  string            `json:"cooldown,omitempty"`
}

type monitorView struct {
	monitor.Monitor
	Cooldown string `json:"cooldown"`
}

func viewMonitor(m monitor.Monitor) monitorView {
	return monitorView{Monitor: m, Cooldown: m.Cooldown.String()}
}

func (in monitorInput) toMonitor() (monitor.Monitor, []spec.FieldError) {
	m := monitor.Monitor{Condition: in.Condition, Action: in.Action, Cooldown: DEFAULT_COOLDOWN}
	var errs []spec.FieldError
	if err := in.Condition.Validate(); err != nil {
		errs = append(errs, spec.FieldError{Path: "/condition", Message: err.Error()})
	}
	if len(in.Action) == 0 || in.Action[0] != '{' {
		errs = append(errs, spec.FieldError{Path: "/action", Message: "action must be a JSON object"})
	}
	if in.Cooldown == "" {
		return m, errs
	}
	cooldown, err := time.ParseDuration(in.Cooldown)
	if err != nil || cooldown < 0 {
		errs = append(errs, spec.FieldError{Path: "/cooldown", Message: "cooldown must be a duration like 15m"})
	}
	m.Cooldown = cooldown
	return m, errs
}

func (h *handler) createMonitor(w http.ResponseWriter, r *http.Request) {
	var in monitorInput
	if !decode(w, r, &in) {
		return
	}
	m, errs := in.toMonitor()
	if len(errs) > 0 {
		writeValidation(w, errs)
		return
	}
	created, err := h.monitors.Create(r.Context(), m)
	if err != nil {
		writeInternal(w, err)
		return
	}
	h.Reload(r.Context())
	writeJSON(w, http.StatusCreated, viewMonitor(created))
}

func (h *handler) listMonitors(w http.ResponseWriter, r *http.Request) {
	all, err := h.monitors.List(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	views := make([]monitorView, len(all))
	for i, m := range all {
		views[i] = viewMonitor(m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"monitors": views})
}

func (h *handler) getMonitor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := h.monitors.Get(r.Context(), id)
	if !writeMonitorErr(w, err) {
		writeJSON(w, http.StatusOK, viewMonitor(m))
	}
}

func (h *handler) deleteMonitor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if writeMonitorErr(w, h.monitors.Delete(r.Context(), id)) {
		return
	}
	h.Reload(r.Context())
	w.WriteHeader(http.StatusNoContent)
}

func writeMonitorErr(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, monitor.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "monitor not found")
	default:
		writeInternal(w, err)
	}
	return true
}
