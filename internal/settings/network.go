package settings

import (
	"context"
	"strings"
)

type Network string

const (
	Testnet Network = "testnet"
	Mainnet Network = "mainnet"

	NETWORK_ENV         = "HERDR_NETWORK"
	TESTNET_RPC_ENV     = "HEDERA_TESTNET_RPC"
	DEFAULT_TESTNET_RPC = "https://testnet.hashio.io/api"
	HEDERA_TESTNET_ID   = "0x128"
	FUND_VAULT_KEY      = "fund_vault"
	FUND_VAULT_ENV      = "HERDR_FUND_VAULT"
)

// Anything but an explicit "mainnet" is testnet: the demo must never trade real funds by accident.
func ParseNetwork(raw string) Network {
	if strings.EqualFold(strings.TrimSpace(raw), string(Mainnet)) {
		return Mainnet
	}
	return Testnet
}

func (n Network) ChainID() string {
	if n == Mainnet {
		return HEDERA_MAINNET_ID
	}
	return HEDERA_TESTNET_ID
}

func (n Network) MirrorURL() string {
	return "https://" + string(n) + ".mirrornode.hedera.com"
}

func (n Network) HashScanURL() string {
	return "https://hashscan.io/" + string(n)
}

func (n Network) TxURL(txHash string) string {
	return n.HashScanURL() + "/transaction/" + txHash
}

func (s *Store) Network() Network {
	return ParseNetwork(s.Env.String(NETWORK_ENV, string(Testnet)))
}

// The user-saved RPC is a mainnet URL, so testnet reads env only.
func (s *Store) testnetRPC() Value {
	if url := s.Env.FirstOf(TESTNET_RPC_ENV); url != "" {
		return Value{url, SOURCE_ENV}
	}
	return Value{DEFAULT_TESTNET_RPC, SOURCE_DEFAULT}
}

func (s *Store) FundVault(ctx context.Context) (string, error) {
	v, err := s.SecretOr(ctx, FUND_VAULT_KEY, FUND_VAULT_ENV)
	return v.Value, err
}

func (s *Store) SetFundVault(ctx context.Context, vault string) error {
	return s.SetSecret(ctx, FUND_VAULT_KEY, vault)
}
