package orchestrator

import (
	"net/http"
	"strings"
)

type draftRequest struct {
	Prompt string `json:"prompt"`
}

// The strategy builder's plain-English mode: compile to a spec here, where the LLM lives, then the Strategy Engine validates it.
func (s *Server) draftStrategy(w http.ResponseWriter, r *http.Request) {
	var req draftRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Prompt) == "" {
		writeError(w, http.StatusBadRequest, "prompt_required", "describe the strategy first")
		return
	}
	if s.Chat == nil || s.Chat.Compile == nil {
		writeError(w, http.StatusConflict, "llm_not_configured", "connect an LLM to compile strategies")
		return
	}
	res, err := s.Chat.Compile(r.Context(), req.Prompt)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"kind": "spec", "spec": res.Spec, "valid": res.Valid, "errors": orEmptySlice(res.Errors)})
}
