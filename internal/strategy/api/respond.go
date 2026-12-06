package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/snehendu098/herdr/internal/strategy/spec"
)

const MAX_REQUEST_BYTES = 1 << 20

var errBadID = errors.New("id must be a positive integer")

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": errorBody{Code: code, Message: message}})
}

func writeInternal(w http.ResponseWriter, err error) {
	slog.Error("strategy api", "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "internal error")
}

func writeValidation(w http.ResponseWriter, errs []spec.FieldError) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
		"error":  errorBody{Code: "validation_failed", Message: "request failed validation"},
		"errors": errs,
	})
}

func decode(w http.ResponseWriter, r *http.Request, out any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MAX_REQUEST_BYTES))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_id", errBadID.Error())
		return 0, false
	}
	return id, true
}
