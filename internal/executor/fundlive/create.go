package fundlive

import (
	"context"
	"fmt"
	"math/big"
	"regexp"

	"github.com/ethereum/go-ethereum/common"

	"github.com/snehendu098/herdr/internal/fund"
	"github.com/snehendu098/herdr/internal/money"
)

const (
	DEFAULT_TVL_CAP_USDC  = "1000000"
	DEFAULT_MAX_TRADE_BPS = 2000
	MAX_BPS               = 10_000
)

var (
	namePattern   = regexp.MustCompile(`^[\w .&'-]{1,64}$`)
	symbolPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,12}$`)
)

type CreateRequest struct {
	Name          string   `json:"name"`
	Symbol        string   `json:"symbol"`
	AllowedAssets []string `json:"allowed_assets"`
	TVLCapUSDC    string   `json:"tvl_cap_usdc"`
	MaxTradeBps   *uint16  `json:"max_trade_bps"`
}

type CreateView struct {
	Vault          string `json:"vault"`
	TxHash         string `json:"tx_hash"`
	TxURL          string `json:"tx_url"`
	UAID           string `json:"uaid"`
	DecisionsTopic string `json:"decisions_topic"`
}

type StateView struct {
	fund.State
	Active   bool   `json:"active"`
	VaultURL string `json:"vault_url"`
}

type FundsView struct {
	Funds  []string `json:"funds"`
	Active string   `json:"active"`
}

func (d *Desk) Create(ctx context.Context, req CreateRequest) (CreateView, error) {
	params, err := d.createParams(req)
	if err != nil {
		return CreateView{}, err
	}
	if params.UAID, params.DecisionsTopic, err = d.Identity.Ensure(ctx, req.Name); err != nil {
		return CreateView{}, fmt.Errorf("fundlive: identity: %w", err)
	}
	vault, txHash, err := d.Chain.CreateFund(ctx, params)
	if err != nil {
		return CreateView{}, err
	}
	view := CreateView{Vault: vault.Hex(), TxHash: txHash, TxURL: d.Network.TxURL(txHash), UAID: params.UAID, DecisionsTopic: params.DecisionsTopic}
	if err := d.Setting.SetFundVault(context.WithoutCancel(ctx), view.Vault); err != nil {
		return view, err
	}
	return view, d.emit(ctx, draft(FundCreated, map[string]any{"vault": view.Vault, "name": req.Name,
		"symbol": req.Symbol, "uaid": view.UAID, "decisions_topic": view.DecisionsTopic, "tx_hash": txHash, "tx_url": view.TxURL}))
}

func (d *Desk) createParams(req CreateRequest) (fund.CreateParams, error) {
	if !namePattern.MatchString(req.Name) || !symbolPattern.MatchString(req.Symbol) {
		return fund.CreateParams{}, fmt.Errorf("%w: name (≤64) and alphanumeric symbol (≤12) required", ErrInvalidFund)
	}
	assets, err := d.allowedAssets(req.AllowedAssets)
	if err != nil {
		return fund.CreateParams{}, err
	}
	tvlCap, err := tvlCapUnits(req.TVLCapUSDC)
	if err != nil {
		return fund.CreateParams{}, err
	}
	maxTrade := uint16(DEFAULT_MAX_TRADE_BPS)
	if req.MaxTradeBps != nil {
		maxTrade = *req.MaxTradeBps
	}
	if maxTrade == 0 || maxTrade > MAX_BPS {
		return fund.CreateParams{}, fmt.Errorf("%w: max_trade_bps must be 1..10000", ErrInvalidFund)
	}
	return fund.CreateParams{Name: req.Name, Symbol: req.Symbol, Executor: d.Chain.Address(),
		AllowedAssets: assets, TVLCap: tvlCap, MaxTradeBps: maxTrade}, nil
}

func (d *Desk) allowedAssets(symbols []string) ([]common.Address, error) {
	if len(symbols) == 0 {
		symbols = d.Tokens.Symbols()
	}
	out := make([]common.Address, 0, len(symbols))
	for _, s := range symbols {
		t, err := d.token(s)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidFund, err)
		}
		out = append(out, common.HexToAddress(t.Address))
	}
	return out, nil
}

func tvlCapUnits(raw string) (*big.Int, error) {
	if raw == "" {
		raw = DEFAULT_TVL_CAP_USDC
	}
	amount, err := money.Parse(raw, fund.USDC_DECIMALS)
	if err != nil || amount.Units().Sign() <= 0 {
		return nil, fmt.Errorf("%w: tvl_cap_usdc must be a positive hUSDC amount", ErrInvalidFund)
	}
	return amount.Units(), nil
}

func (d *Desk) SetActive(ctx context.Context, vault string) error {
	funds, err := d.Chain.Funds(ctx)
	if err != nil {
		return err
	}
	for _, f := range funds {
		if common.IsHexAddress(vault) && f == common.HexToAddress(vault) {
			return d.Setting.SetFundVault(ctx, f.Hex())
		}
	}
	return fmt.Errorf("%w: %s", ErrUnknownFund, vault)
}

func (d *Desk) ActiveState(ctx context.Context) (StateView, error) {
	vault, err := d.ActiveVault(ctx)
	if err != nil {
		return StateView{}, err
	}
	state, err := d.Chain.State(ctx, vault)
	return StateView{State: state, Active: true, VaultURL: d.Network.HashScanURL() + "/contract/" + vault.Hex()}, err
}

func (d *Desk) List(ctx context.Context) (FundsView, error) {
	funds, err := d.Chain.Funds(ctx)
	if err != nil {
		return FundsView{}, err
	}
	view := FundsView{Funds: make([]string, len(funds))}
	for i, f := range funds {
		view.Funds[i] = f.Hex()
	}
	if active, err := d.ActiveVault(ctx); err == nil {
		view.Active = active.Hex()
	}
	return view, nil
}
