package api

import (
	"errors"
	"net/http"

	"github.com/snehendu098/herdr/internal/executor/fundlive"
)

var errFundUnavailable = errors.New("fund desk runs on testnet only and needs HEDERA_TESTNET_OPERATOR_KEY")

func (h *HTTP) registerFund(mux *http.ServeMux) {
	mux.HandleFunc("GET /fund", h.withFund(h.fundState))
	mux.HandleFunc("GET /funds", h.withFund(h.funds))
	mux.HandleFunc("POST /fund", human(h.withFund(h.createFund)))
	mux.HandleFunc("POST /fund/settle", human(h.withFund(h.settleFund)))
	mux.HandleFunc("POST /fund/active", human(h.withFund(h.setActiveFund)))
	mux.HandleFunc("GET /fund/investors", h.withFund(h.fundInvestors))
	mux.HandleFunc("POST /fund/investors", human(h.withFund(h.addInvestor)))
	mux.HandleFunc("DELETE /fund/investors/{address}", human(h.withFund(h.removeInvestor)))
}

func (h *HTTP) withFund(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.Fund == nil {
			writeError(w, errFundUnavailable)
			return
		}
		next(w, r)
	}
}

func (h *HTTP) fundState(w http.ResponseWriter, r *http.Request) {
	view, err := h.Fund.ActiveState(r.Context())
	respond(w, view, err)
}

func (h *HTTP) funds(w http.ResponseWriter, r *http.Request) {
	view, err := h.Fund.List(r.Context())
	respond(w, view, err)
}

func (h *HTTP) createFund(w http.ResponseWriter, r *http.Request) {
	var req fundlive.CreateRequest
	if err := decode(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	view, err := h.Fund.Create(r.Context(), req)
	respond(w, view, err)
}

func (h *HTTP) settleFund(w http.ResponseWriter, r *http.Request) {
	view, err := h.Fund.SettleActive(r.Context())
	respond(w, view, err)
}

func (h *HTTP) setActiveFund(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Vault string `json:"vault"`
	}
	if err := decode(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	if err := h.Fund.SetActive(r.Context(), body.Vault); err != nil {
		writeError(w, err)
		return
	}
	view, err := h.Fund.List(r.Context())
	respond(w, view, err)
}

func (h *HTTP) fundInvestors(w http.ResponseWriter, r *http.Request) {
	view, err := h.Fund.Investors(r.Context())
	respond(w, view, err)
}

func (h *HTTP) addInvestor(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address string `json:"address"`
	}
	if err := decode(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	view, err := h.Fund.SetInvestor(r.Context(), body.Address, true)
	respond(w, view, err)
}

func (h *HTTP) removeInvestor(w http.ResponseWriter, r *http.Request) {
	view, err := h.Fund.SetInvestor(r.Context(), r.PathValue("address"), false)
	respond(w, view, err)
}
