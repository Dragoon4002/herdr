package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/strategy/schedule"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

const (
	DEFAULT_EVENT_LIMIT = 100
	MAX_EVENT_LIMIT     = 500
)

type eventView struct {
	ID       int64           `json:"id"`
	TS       time.Time       `json:"ts"`
	Source   string          `json:"source"`
	Type     string          `json:"type"`
	Severity string          `json:"severity"`
	Payload  json.RawMessage `json:"payload"`
	CauseID  *int64          `json:"cause_id"`
	Depth    int             `json:"depth"`
}

func eventLimit(raw string) int {
	limit, err := strconv.Atoi(raw)
	if err != nil || limit <= 0 {
		return DEFAULT_EVENT_LIMIT
	}
	return min(limit, MAX_EVENT_LIMIT)
}

func (h *handler) listEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sinceID, _ := strconv.ParseInt(q.Get("since_id"), 10, 64)
	rows, err := h.DB.Query(r.Context(), `SELECT id, ts, source, type, severity, payload, cause_id, depth
		FROM shared.events WHERE id > $1 AND ($2 = '' OR type = $2) ORDER BY id LIMIT $3`,
		sinceID, q.Get("type"), eventLimit(q.Get("limit")))
	if err != nil {
		writeInternal(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[eventView])
	if err != nil {
		writeInternal(w, err)
		return
	}
	for i := range list {
		list[i].TS = list[i].TS.UTC()
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": append([]eventView{}, list...)})
}

func (h *handler) upsertSchedule(w http.ResponseWriter, r *http.Request) {
	var in schedule.Entry
	if !decode(w, r, &in) {
		return
	}
	if err := in.Validate(); err != nil {
		writeValidation(w, []spec.FieldError{{Path: "", Message: err.Error()}})
		return
	}
	if err := h.Scheduler.Upsert(r.Context(), in); err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func (h *handler) listSchedule(w http.ResponseWriter, r *http.Request) {
	entries, err := h.Scheduler.List(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedules": entries})
}
