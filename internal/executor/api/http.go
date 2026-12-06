package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

const MAX_BODY_BYTES = 64 << 10

type HTTP struct {
	Core
}

func (h *HTTP) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /portfolio", h.portfolio)
	mux.HandleFunc("GET /orders", h.orders)
	mux.HandleFunc("POST /propose", h.propose)
	mux.HandleFunc("POST /orders/{id}/cancel", h.cancel)
	mux.HandleFunc("GET /approvals", h.approvals)
	mux.HandleFunc("POST /approvals/{id}", human(h.decideApproval))
	mux.HandleFunc("GET /limits", h.limits)
	mux.HandleFunc("POST /limits", h.proposeLimits)
	mux.HandleFunc("POST /limits/pending/{id}/confirm", human(h.confirmLimit))
	mux.HandleFunc("GET /mode", h.mode)
	mux.HandleFunc("POST /mode", h.setMode)
	mux.HandleFunc("POST /pause", h.pause)
	mux.HandleFunc("POST /resume", human(h.resume))
	mux.HandleFunc("GET /wallet", h.wallet)
	mux.HandleFunc("POST /wallet/import", human(h.walletImport))
	mux.HandleFunc("POST /wallet/generate", human(h.walletGenerate))
	mux.HandleFunc("POST /wallet/unlock", human(h.walletUnlock))
	mux.HandleFunc("GET /decisions/hcs", h.records)
	mux.HandleFunc("GET /settings/network", human(h.network))
	mux.HandleFunc("PUT /settings/network", human(h.setNetwork))
	h.registerFund(mux)
}

// Decode errors are reported without detail: wallet bodies carry secrets that must never be echoed.
func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MAX_BODY_BYTES))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: invalid JSON body", errBadRequest)
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: bad id", errBadRequest)
	}
	return id, nil
}

func modeParam(r *http.Request) (trade.Mode, error) {
	mode := trade.Mode(r.URL.Query().Get("mode"))
	if mode != "" && !mode.Valid() {
		return "", policy.ErrInvalidMode
	}
	return mode, nil
}

func respond(w http.ResponseWriter, body any, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, body)
}

func (h *HTTP) portfolio(w http.ResponseWriter, r *http.Request) {
	mode, err := modeParam(r)
	if err == nil {
		mode, err = h.Core.Mode(r.Context(), mode)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	view, err := h.Engine.Portfolio(r.Context(), mode)
	respond(w, view, err)
}

func (h *HTTP) orders(w http.ResponseWriter, r *http.Request) {
	mode, err := modeParam(r)
	if err != nil {
		writeError(w, err)
		return
	}
	view, err := h.Orders(r.Context(), r.URL.Query().Get("status"), mode)
	respond(w, view, err)
}

func (h *HTTP) propose(w http.ResponseWriter, r *http.Request) {
	var a trade.Action
	err := decode(w, r, &a)
	if err == nil {
		a.Source, err = tradeSource(r, a.Source)
	}
	if err == nil && a.SkipRisk && !isHuman(r) {
		err = errHumanOnly
	}
	if err != nil {
		writeError(w, err)
		return
	}
	result, err := h.Engine.Propose(r.Context(), a)
	respond(w, result, err)
}

func (h *HTTP) cancel(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	view, err := h.Cancel(r.Context(), id)
	respond(w, view, err)
}

func (h *HTTP) approvals(w http.ResponseWriter, r *http.Request) {
	view, err := h.Approvals(r.Context(), r.URL.Query().Get("status"))
	respond(w, view, err)
}

func (h *HTTP) decideApproval(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Approve bool `json:"approve"`
	}
	id, err := pathID(r)
	if err == nil {
		err = decode(w, r, &body)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	approval, result, err := h.Engine.DecideApproval(r.Context(), id, body.Approve)
	respond(w, map[string]any{"approval": approval, "execution": result}, err)
}
