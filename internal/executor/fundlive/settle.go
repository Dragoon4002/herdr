package fundlive

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/snehendu098/herdr/internal/fund"
	"github.com/snehendu098/herdr/internal/money"
)

const SETTLE_EVERY = time.Hour

type SettleView struct {
	Vault         string `json:"vault"`
	TxHash        string `json:"tx_hash"`
	TxURL         string `json:"tx_url"`
	NAVUSD        string `json:"nav_usd"`
	SharePriceUSD string `json:"share_price_usd"`
	Deposits      int64  `json:"deposits"`
	Redemptions   int64  `json:"redemptions"`
}

func (d *Desk) SettleActive(ctx context.Context) (SettleView, error) {
	vault, err := d.ActiveVault(ctx)
	if err != nil {
		return SettleView{}, err
	}
	state, err := d.Chain.State(ctx, vault)
	if err != nil {
		return SettleView{}, err
	}
	return d.settle(ctx, vault, state)
}

// Settle mints and pays at NAV, so every held asset needs a fresh oracle price first.
func (d *Desk) settle(ctx context.Context, vault common.Address, state fund.State) (SettleView, error) {
	if err := d.syncPrices(ctx, heldSymbols(state)...); err != nil {
		return SettleView{}, err
	}
	res, err := d.Chain.Settle(ctx, vault)
	if err != nil {
		return SettleView{}, err
	}
	view := settleView(vault, res, d.Network.TxURL(res.TxHash))
	err = d.emit(ctx, draft(FundSettled, map[string]any{"vault": view.Vault, "nav_usd": view.NAVUSD,
		"share_price_usd": view.SharePriceUSD, "deposits": view.Deposits, "redemptions": view.Redemptions,
		"tx_hash": view.TxHash, "tx_url": view.TxURL}))
	d.announce(vault, map[string]any{"t": "settle", "v": 1, "fund": view.Vault, "nav": view.NAVUSD,
		"share": view.SharePriceUSD, "deposits": view.Deposits, "redemptions": view.Redemptions,
		"tx": view.TxHash, "ts": d.Now().Unix()})
	return view, err
}

func settleView(vault common.Address, res fund.SettleResult, url string) SettleView {
	view := SettleView{Vault: vault.Hex(), TxHash: res.TxHash, TxURL: url, NAVUSD: "0", SharePriceUSD: "0"}
	if res.NavUSD != nil {
		view.NAVUSD = money.FromUnits(res.NavUSD, fund.USD_DECIMALS).String()
		view.SharePriceUSD = money.FromUnits(res.SharePriceUSD, fund.USD_DECIMALS).String()
		view.Deposits, view.Redemptions = res.Deposits.Int64(), res.Redemptions.Int64()
	}
	return view
}

func heldSymbols(state fund.State) []string {
	var out []string
	for _, h := range state.Holdings {
		if h.Units != "0" && h.Units != "" {
			out = append(out, h.Symbol)
		}
	}
	return out
}

// Settling costs gas and needs fresh prices, so vaults with nothing queued are skipped.
func (d *Desk) SettlePending(ctx context.Context) ([]SettleView, error) {
	funds, err := d.Chain.Funds(ctx)
	if err != nil {
		return nil, err
	}
	var settled []SettleView
	var errs []error
	for _, vault := range funds {
		state, err := d.Chain.State(ctx, vault)
		if err != nil || !state.Pending.Any() {
			errs = append(errs, err)
			continue
		}
		view, err := d.settle(ctx, vault, state)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		settled = append(settled, view)
	}
	return settled, errors.Join(errs...)
}

func (d *Desk) RunSettleLoop(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			settled, err := d.SettlePending(ctx)
			if err != nil {
				slog.Warn("fundlive: settle loop", "err", err)
			}
			for _, s := range settled {
				slog.Info("fundlive: settled", "vault", s.Vault, "tx", s.TxHash)
			}
		}
	}
}
