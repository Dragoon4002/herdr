package api

import (
	"context"
	"net/http"
	"strconv"

	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/executor/wallet"
	"github.com/snehendu098/herdr/internal/money"
)

const HUMAN_ACTOR = "user"

func (h *HTTP) limits(w http.ResponseWriter, r *http.Request) {
	view, err := h.Limits(r.Context())
	respond(w, view, err)
}

func (h *HTTP) proposeLimits(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Changes map[string]string `json:"changes"`
		By      string            `json:"by"`
	}
	if err := decode(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	result, err := policy.Propose(r.Context(), h.Engine.DB, body.Changes, h.actor(r, body.By))
	respond(w, result, err)
}

// Only a verified human may sign as "user"; anyone else is recorded under the name they claim.
func (h *HTTP) actor(r *http.Request, claimed string) string {
	if h.isHuman(r) {
		return HUMAN_ACTOR
	}
	if claimed == "" || claimed == HUMAN_ACTOR {
		return "agent:unknown"
	}
	return claimed
}

func (h *HTTP) confirmLimit(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	change, err := policy.Confirm(r.Context(), h.Engine.DB, id, HUMAN_ACTOR)
	respond(w, change, err)
}

func (h *HTTP) mode(w http.ResponseWriter, r *http.Request) {
	view, err := h.ModeView(r.Context())
	respond(w, view, err)
}

func (h *HTTP) setMode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode         trade.Mode `json:"mode"`
		Confirmation string     `json:"confirmation"`
	}
	if err := decode(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	if body.Mode != trade.Live {
		result, err := policy.ProposeMode(r.Context(), h.Engine.DB, body.Mode, h.actor(r, ""))
		respond(w, result, err)
		return
	}
	if !h.isHuman(r) {
		writeError(w, errHumanOnly)
		return
	}
	view, err := h.GoLive(r.Context(), body.Confirmation)
	respond(w, view, err)
}

func (h *HTTP) pause(w http.ResponseWriter, r *http.Request) {
	err := h.Engine.Pause(r.Context(), h.actor(r, r.URL.Query().Get("by")))
	respond(w, map[string]bool{"paused": true}, err)
}

func (h *HTTP) resume(w http.ResponseWriter, r *http.Request) {
	err := h.Engine.Resume(r.Context(), HUMAN_ACTOR)
	respond(w, map[string]bool{"paused": false}, err)
}

type balanceView struct {
	Amount   string `json:"amount"`
	Decimals uint8  `json:"decimals"`
}

func (h *HTTP) wallet(w http.ResponseWriter, r *http.Request) {
	info, err := h.Wallet.Info(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"account_id": info.AccountID, "evm_address": info.EVMAddress,
		"locked": info.Locked, "created_via": info.CreatedVia, "balances": h.balances(r.Context(), info)})
}

// Balances are best effort: a locked wallet or an unfunded hollow account still shows its address.
func (h *HTTP) balances(ctx context.Context, info wallet.Info) map[string]balanceView {
	if h.Live == nil || info.AccountID == "" {
		return nil
	}
	held, err := h.Live.Balances(ctx)
	if err != nil {
		return nil
	}
	return toBalanceViews(held)
}

func toBalanceViews(held map[string]money.Amount) map[string]balanceView {
	views := make(map[string]balanceView, len(held))
	for symbol, amount := range held {
		views[symbol] = balanceView{Amount: amount.Units().String(), Decimals: amount.Decimals()}
	}
	return views
}

func (h *HTTP) walletImport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PrivateKey string `json:"private_key"`
		AccountID  string `json:"account_id"`
		Passphrase string `json:"passphrase"`
	}
	if err := decode(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	info, err := h.Wallet.Import(r.Context(), body.PrivateKey, body.AccountID, body.Passphrase)
	respond(w, info, err)
}

func (h *HTTP) walletGenerate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Passphrase string `json:"passphrase"`
	}
	if err := decode(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	info, err := h.Wallet.Generate(r.Context(), body.Passphrase)
	respond(w, info, err)
}

func (h *HTTP) walletUnlock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Passphrase string `json:"passphrase"`
	}
	if err := decode(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	if err := h.Wallet.Unlock(r.Context(), body.Passphrase); err != nil {
		writeError(w, err)
		return
	}
	info, err := h.Wallet.Info(r.Context())
	respond(w, info, err)
}

func (h *HTTP) records(w http.ResponseWriter, r *http.Request) {
	var decisionID *int64
	if raw := r.URL.Query().Get("decision_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeError(w, errBadRequest)
			return
		}
		decisionID = &id
	}
	view, err := h.Records(r.Context(), decisionID)
	respond(w, view, err)
}
