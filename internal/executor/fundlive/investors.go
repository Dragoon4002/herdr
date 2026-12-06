package fundlive

import (
	"context"
	"fmt"

	"github.com/ethereum/go-ethereum/common"

	"github.com/snehendu098/herdr/internal/fund"
)

type InvestorsView struct {
	Vault     string   `json:"vault"`
	Investors []string `json:"investors"`
}

type InvestorTxView struct {
	Vault    string `json:"vault"`
	Investor string `json:"investor"`
	Allowed  bool   `json:"allowed"`
	TxHash   string `json:"tx_hash"`
	TxURL    string `json:"tx_url"`
}

func (d *Desk) Investors(ctx context.Context) (InvestorsView, error) {
	vault, err := d.ActiveVault(ctx)
	if err != nil {
		return InvestorsView{}, err
	}
	list, err := d.Chain.Investors(ctx, vault)
	if err != nil {
		return InvestorsView{}, err
	}
	view := InvestorsView{Vault: vault.Hex(), Investors: make([]string, len(list))}
	for i, a := range list {
		view.Investors[i] = a.Hex()
	}
	return view, nil
}

func (d *Desk) SetInvestor(ctx context.Context, investor string, allowed bool) (InvestorTxView, error) {
	if !common.IsHexAddress(investor) || common.HexToAddress(investor).Hex() == fund.ZERO_ADDRESS {
		return InvestorTxView{}, fmt.Errorf("%w: %q", ErrBadInvestor, investor)
	}
	vault, err := d.ActiveVault(ctx)
	if err != nil {
		return InvestorTxView{}, err
	}
	addr := common.HexToAddress(investor)
	txHash, err := d.Chain.SetInvestor(ctx, vault, addr, allowed)
	if err != nil {
		return InvestorTxView{}, err
	}
	view := InvestorTxView{Vault: vault.Hex(), Investor: addr.Hex(), Allowed: allowed, TxHash: txHash, TxURL: d.Network.TxURL(txHash)}
	return view, d.emit(ctx, draft(FundInvestor, map[string]any{"vault": view.Vault, "investor": view.Investor,
		"allowed": allowed, "tx_hash": txHash, "tx_url": view.TxURL}))
}
