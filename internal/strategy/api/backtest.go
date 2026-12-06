package api

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/backtest"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

const MAX_BACKTEST_RANGE = 2 * 365 * DAY

type backtestInput struct {
	Strategy strategyInput `json:"strategy"`
	From     time.Time     `json:"from"`
	To       time.Time     `json:"to"`
}

func checkRange(in *backtestInput) []spec.FieldError {
	if in.To.IsZero() {
		in.To = time.Now().UTC()
	}
	switch {
	case in.From.IsZero():
		return []spec.FieldError{{Path: "/from", Message: "from is required (RFC 3339)"}}
	case !in.From.Before(in.To):
		return []spec.FieldError{{Path: "/from", Message: "from must be before to"}}
	case in.To.Sub(in.From) > MAX_BACKTEST_RANGE:
		return []spec.FieldError{{Path: "/to", Message: "range longer than two years"}}
	}
	return nil
}

func (h *handler) startBacktest(w http.ResponseWriter, r *http.Request) {
	var in backtestInput
	if !decode(w, r, &in) {
		return
	}
	if errs := checkRange(&in); len(errs) > 0 {
		writeValidation(w, errs)
		return
	}
	st, ok := h.readStrategy(w, r, in.Strategy)
	if !ok {
		return
	}
	if bars := in.To.Sub(in.From) / spec.TIMEFRAMES[st.Spec.Timeframe]; bars > spec.MAX_BARS {
		writeValidation(w, []spec.FieldError{{Path: "/to", Message: fmt.Sprintf("range spans %d bars, max %d", bars, spec.MAX_BARS)}})
		return
	}
	id, err := h.Backtests.Start(r.Context(), st, in.From, in.To)
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]int64{"id": id})
}

func (h *handler) getBacktest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	rec, err := h.Backtests.Get(r.Context(), id)
	if errors.Is(err, backtest.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "backtest not found")
		return
	}
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}
