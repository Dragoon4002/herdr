package pricebot

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/snehendu098/herdr/internal/hedera"
	"github.com/snehendu098/herdr/internal/marketdata"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/service"
)

const (
	DEFAULT_TESTNET_RPC = "https://testnet.hashio.io/api"
	// Vault NAV is valued at oracle prices, so without a steady post it freezes between trades.
	DEFAULT_SYNC_EVERY = 5 * time.Minute
	MAX_SYNC_BODY      = 4 << 10
)

type API struct {
	Bot    *Bot
	Reason string
}

type statusResponse struct {
	Enabled     bool        `json:"enabled"`
	Reason      string      `json:"reason,omitempty"`
	Oracle      string      `json:"oracle"`
	PricesTopic string      `json:"prices_topic"`
	Syncs       int         `json:"syncs"`
	SpentHBAR   string      `json:"spent_hbar"`
	Last        *SyncResult `json:"last"`
	LastError   string      `json:"last_error,omitempty"`
}

// Register wires the on-demand price bot; it is disabled, not failing, without a key or oracle address.
func Register(hcs HCSPublisher) service.Register {
	return func(ctx context.Context, mux *http.ServeMux, deps service.Deps) error {
		deployments, err := marketdata.LoadDeployments(marketdata.DeploymentsPath(deps.Env))
		if err != nil {
			return err
		}
		bot := &Bot{Deployments: deployments, HCS: hcs, Prices: redisPrices(deps)}
		api := &API{Bot: bot, Reason: connect(ctx, deps, bot)}
		api.Routes(mux)
		if bot.Chain != nil {
			go bot.syncEvery(ctx, deps.Env.Duration("PRICEBOT_SYNC_EVERY", DEFAULT_SYNC_EVERY))
		}
		return nil
	}
}

func connect(ctx context.Context, deps service.Deps, bot *Bot) string {
	key := deps.Env.String("HEDERA_TESTNET_OPERATOR_KEY", "")
	if key == "" || !marketdata.HasAddress(bot.Deployments.Oracle) {
		return "missing HEDERA_TESTNET_OPERATOR_KEY or oracle address"
	}
	client, err := hedera.Dial(ctx, deps.Env.String("HEDERA_TESTNET_RPC", DEFAULT_TESTNET_RPC))
	if err != nil {
		return err.Error()
	}
	chain, err := NewEVMOracle(client, common.HexToAddress(bot.Deployments.Oracle), key, TESTNET_CHAIN_ID)
	if err != nil {
		return err.Error()
	}
	bot.Chain = chain
	slog.Info("pricebot: enabled", "oracle", bot.Deployments.Oracle, "poster", chain.from.Hex())
	return ""
}

func (b *Bot) syncEvery(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := b.Sync(ctx, nil); err != nil {
				slog.Warn("pricebot: periodic sync", "err", err)
			}
		}
	}
}

func redisPrices(deps service.Deps) func(context.Context, string) (string, error) {
	return func(ctx context.Context, symbol string) (string, error) {
		tick, err := redisx.LatestPrice(ctx, deps.Redis, marketdata.VenueHyperliquid, symbol)
		return tick.Px, err
	}
}

func (a *API) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /pricebot/sync", a.sync)
	mux.HandleFunc("GET /pricebot/status", a.status)
}

func (a *API) sync(w http.ResponseWriter, r *http.Request) {
	if a.Reason != "" {
		writeError(w, http.StatusServiceUnavailable, "pricebot_disabled", a.Reason)
		return
	}
	var req struct {
		Symbols []string `json:"symbols"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, MAX_SYNC_BODY)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "bad_request", "body must be {\"symbols\":[...]}")
		return
	}
	res, err := a.Bot.SyncPrices(r.Context(), req.Symbols)
	if err != nil {
		writeSyncError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func writeSyncError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrUnknownSymbol):
		writeError(w, http.StatusBadRequest, "unknown_symbol", err.Error())
	case errors.Is(err, ErrNoPrice):
		writeError(w, http.StatusServiceUnavailable, "stale_price", err.Error())
	default:
		writeError(w, http.StatusBadGateway, "oracle_failed", err.Error())
	}
}

func (a *API) status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.Bot.status(a.Reason))
}

func (b *Bot) status(reason string) statusResponse {
	b.mu.Lock()
	defer b.mu.Unlock()
	return statusResponse{Enabled: reason == "", Reason: reason, Oracle: b.Deployments.Oracle, PricesTopic: b.Deployments.PricesTopic,
		Syncs: b.syncs, SpentHBAR: formatUnits(feeOrZero(b.spentWei), WEI_DECIMALS), Last: b.last, LastError: b.lastErr}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
