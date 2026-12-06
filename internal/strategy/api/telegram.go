package api

import (
	"encoding/json"
	"net/http"

	"github.com/snehendu098/herdr/internal/settings"
)

const (
	PRINCIPAL_HEADER = "X-Herdr-Principal"
	HUMAN            = "human"
)

type telegramSettings struct {
	store *settings.Store
}

func registerTelegram(mux *http.ServeMux, store *settings.Store) {
	t := telegramSettings{store: store}
	mux.HandleFunc("GET /integrations/telegram", humanOnly(t.get))
	mux.HandleFunc("PUT /integrations/telegram", humanOnly(t.put))
}

// Caddy sets the principal after forward_auth; a missing header is an internal caller, never a human.
func humanOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(PRINCIPAL_HEADER) != HUMAN {
			writeError(w, http.StatusForbidden, "human_only", "only the dashboard user may do this")
			return
		}
		next(w, r)
	}
}

func (t telegramSettings) get(w http.ResponseWriter, r *http.Request) {
	token, err := t.store.SecretOr(r.Context(), settings.TELEGRAM_TOKEN_KEY, "TELEGRAM_BOT_TOKEN")
	if err != nil {
		writeInternal(w, err)
		return
	}
	chat, err := t.store.SecretOr(r.Context(), settings.TELEGRAM_CHAT_KEY, "TELEGRAM_CHAT_ID")
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"configured": token.Value != "" && chat.Value != "", "chat_id": chat.Value})
}

func (t telegramSettings) put(w http.ResponseWriter, r *http.Request) {
	var body struct {
		BotToken string `json:"bot_token"`
		ChatID   string `json:"chat_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.BotToken == "" || body.ChatID == "" {
		writeError(w, http.StatusUnprocessableEntity, "invalid_telegram", "bot_token and chat_id are required")
		return
	}
	if err := t.save(r, body.BotToken, body.ChatID); err != nil {
		writeInternal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (t telegramSettings) save(r *http.Request, token, chatID string) error {
	if err := t.store.SetSecret(r.Context(), settings.TELEGRAM_TOKEN_KEY, token); err != nil {
		return err
	}
	return t.store.SetSecret(r.Context(), settings.TELEGRAM_CHAT_KEY, chatID)
}
