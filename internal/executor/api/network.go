package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/settings"
	"github.com/snehendu098/herdr/internal/sodax"
)

// One USDC: the probe only proves the key is accepted.
const PROBE_AMOUNT = "1000000"

var (
	errRPCInvalid   = errors.New("hedera rpc url is invalid or unreachable")
	errWrongChain   = errors.New("hedera rpc is on the wrong network")
	errSODAXInvalid = errors.New("sodax api key was rejected")
)

type rpcView struct {
	URLMasked string `json:"url_masked"`
	Source    string `json:"source"`
}

type networkView struct {
	HederaRPC   rpcView `json:"hedera_rpc"`
	SODAXKeySet bool    `json:"sodax_key_set"`
}

type networkUpdate struct {
	HederaRPCURL *string `json:"hedera_rpc_url"`
	SODAXAPIKey  *string `json:"sodax_api_key"`
}

func (h *HTTP) network(w http.ResponseWriter, r *http.Request) {
	view, err := h.NetworkView(r.Context())
	respond(w, view, err)
}

func (h *HTTP) setNetwork(w http.ResponseWriter, r *http.Request) {
	var body networkUpdate
	if err := decode(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	if err := h.SetNetwork(r.Context(), body); err != nil {
		writeError(w, err)
		return
	}
	view, err := h.NetworkView(r.Context())
	respond(w, view, err)
}

func (c *Core) NetworkView(ctx context.Context) (networkView, error) {
	rpc, err := c.Settings.HederaRPC(ctx)
	if err != nil {
		return networkView{}, err
	}
	key, err := c.Settings.SODAXKey(ctx)
	return networkView{HederaRPC: rpcView{URLMasked: settings.Mask(rpc.Value), Source: rpc.Source},
		SODAXKeySet: key.Value != ""}, err
}

// Both values are validated before either is stored, so a bad pair never half-applies.
func (c *Core) SetNetwork(ctx context.Context, u networkUpdate) error {
	if u.HederaRPCURL != nil {
		if err := checkRPC(ctx, c.SodaxBase.HTTP, *u.HederaRPCURL, c.Settings.Network()); err != nil {
			return err
		}
	}
	if u.SODAXAPIKey != nil {
		if err := c.checkSODAXKey(ctx, *u.SODAXAPIKey); err != nil {
			return err
		}
	}
	return c.storeNetwork(ctx, u)
}

func (c *Core) storeNetwork(ctx context.Context, u networkUpdate) error {
	if u.HederaRPCURL != nil {
		if err := c.Settings.SetSecret(ctx, settings.HEDERA_RPC_KEY, *u.HederaRPCURL); err != nil {
			return err
		}
	}
	if u.SODAXAPIKey != nil {
		return c.Settings.SetSecret(ctx, settings.SODAX_KEY, *u.SODAXAPIKey)
	}
	return nil
}

func checkRPC(ctx context.Context, client *http.Client, url string, network settings.Network) error {
	err := settings.CheckHederaRPC(ctx, client, url, network)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, settings.ErrWrongChain):
		return errWrongChain
	}
	return errRPCInvalid
}

func (c *Core) checkSODAXKey(ctx context.Context, key string) error {
	if key == "" {
		return nil
	}
	probe := sodax.Client{BaseURL: c.SodaxBase.BaseURL, APIKey: key, HTTP: c.SodaxBase.HTTP}
	reg := tokens.SaucerSwap()
	_, err := probe.Quote(ctx, reg["USDC"].EVMAddress, reg[tokens.HBAR].EVMAddress, PROBE_AMOUNT)
	if err == nil || errors.Is(err, sodax.ErrNoPath) {
		return nil
	}
	return errSODAXInvalid
}
