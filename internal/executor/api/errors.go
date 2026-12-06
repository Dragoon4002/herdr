package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/snehendu098/herdr/internal/executor/approvals"
	"github.com/snehendu098/herdr/internal/executor/engine"
	"github.com/snehendu098/herdr/internal/executor/fundlive"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/limitorders"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/executor/wallet"
)

type apiError struct {
	status int
	code   string
}

var errorTable = []struct {
	target error
	apiError
}{
	{trade.ErrInvalidAction, apiError{http.StatusBadRequest, "invalid_action"}},
	{policy.ErrInvalidLimit, apiError{http.StatusBadRequest, "invalid_limit"}},
	{policy.ErrInvalidMode, apiError{http.StatusBadRequest, "invalid_mode"}},
	{policy.ErrConfirmation, apiError{http.StatusBadRequest, "confirmation_required"}},
	{policy.ErrNotPending, apiError{http.StatusConflict, "not_pending"}},
	{policy.ErrLimitChanged, apiError{http.StatusConflict, "limit_changed"}},
	{approvals.ErrNotPending, apiError{http.StatusConflict, "not_pending"}},
	{approvals.ErrExpired, apiError{http.StatusConflict, "approval_expired"}},
	{ledger.ErrNotFound, apiError{http.StatusNotFound, "not_found"}},
	{limitorders.ErrNotOpen, apiError{http.StatusConflict, "order_not_open"}},
	{engine.ErrLiveUnavailable, apiError{http.StatusConflict, "live_unavailable"}},
	{engine.ErrDuplicateDecision, apiError{http.StatusConflict, "duplicate_decision"}},
	{engine.ErrNoAccount, apiError{http.StatusConflict, "account_pending"}},
	{wallet.ErrLocked, apiError{http.StatusConflict, "wallet_locked"}},
	{wallet.ErrNoWallet, apiError{http.StatusNotFound, "wallet_missing"}},
	{wallet.ErrExists, apiError{http.StatusConflict, "wallet_exists"}},
	{wallet.ErrBadPassphrase, apiError{http.StatusUnauthorized, "bad_passphrase"}},
	{wallet.ErrWeakPassphrase, apiError{http.StatusBadRequest, "weak_passphrase"}},
	{wallet.ErrAccountMismatch, apiError{http.StatusBadRequest, "account_mismatch"}},
	{wallet.ErrInvalidKey, apiError{http.StatusBadRequest, "invalid_key"}},
	{fundlive.ErrNoFund, apiError{http.StatusNotFound, "fund_missing"}},
	{fundlive.ErrUnknownFund, apiError{http.StatusNotFound, "fund_not_found"}},
	{fundlive.ErrInvalidFund, apiError{http.StatusBadRequest, "invalid_fund"}},
	{fundlive.ErrUnknownToken, apiError{http.StatusBadRequest, "unknown_token"}},
	{fundlive.ErrBadInvestor, apiError{http.StatusBadRequest, "invalid_investor"}},
	{fundlive.ErrPriceSync, apiError{http.StatusBadGateway, "price_sync_failed"}},
	{errFundUnavailable, apiError{http.StatusConflict, "fund_unavailable"}},
	{errBadRequest, apiError{http.StatusBadRequest, "bad_request"}},
	{errHumanOnly, apiError{http.StatusForbidden, "human_only"}},
	{errRPCInvalid, apiError{http.StatusUnprocessableEntity, "rpc_invalid"}},
	{errWrongChain, apiError{http.StatusUnprocessableEntity, "rpc_wrong_chain"}},
	{errSODAXInvalid, apiError{http.StatusUnprocessableEntity, "sodax_key_invalid"}},
	{errForbidden, apiError{http.StatusForbidden, "forbidden"}},
	{errUnauthorized, apiError{http.StatusUnauthorized, "unauthorized"}},
}

var (
	errBadRequest = errors.New("bad request")
	errHumanOnly  = errors.New("this endpoint requires a human session")
)

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Unknown errors are logged and replaced by a generic message so internals never leak to clients.
func writeError(w http.ResponseWriter, err error) {
	for _, entry := range errorTable {
		if errors.Is(err, entry.target) {
			writeJSON(w, entry.status, errorBody(entry.code, err.Error()))
			return
		}
	}
	slog.Error("executor api", "err", err)
	writeJSON(w, http.StatusInternalServerError, errorBody("internal", "internal error"))
}

func errorBody(code, message string) map[string]any {
	return map[string]any{"error": map[string]string{"code": code, "message": message}}
}
