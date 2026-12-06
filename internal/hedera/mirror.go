package hedera

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"time"
)

const (
	DEFAULT_MIRROR_URL = "https://mainnet.mirrornode.hedera.com"
	MIRROR_PAGE_LIMIT  = 100
	MIRROR_RETRIES     = 3
	MIRROR_BACKOFF     = 500 * time.Millisecond
	MAX_ERROR_BODY     = 2 << 10
)

var (
	ErrNotFound    = errors.New("hedera: not found on mirror node")
	ErrRateLimited = errors.New("hedera: mirror node rate limited")
)

type Mirror struct {
	BaseURL string
	HTTP    *http.Client
}

type Account struct {
	Account    string `json:"account"`
	EVMAddress string `json:"evm_address"`
	Key        struct {
		Type string `json:"_type"`
		Key  string `json:"key"`
	} `json:"key"`
	Balance struct {
		Balance int64 `json:"balance"`
	} `json:"balance"`
}

type TokenBalance struct {
	TokenID string `json:"token_id"`
	Balance int64  `json:"balance"`
}

// Accepts an account id (0.0.x) or an EVM address alias.
func (m Mirror) Account(ctx context.Context, idOrAddress string) (Account, error) {
	var account Account
	err := m.get(ctx, "/api/v1/accounts/"+url.PathEscape(idOrAddress), &account)
	return account, err
}

func (m Mirror) TokenBalances(ctx context.Context, accountID string) ([]TokenBalance, error) {
	var page struct {
		Tokens []TokenBalance `json:"tokens"`
	}
	path := fmt.Sprintf("/api/v1/accounts/%s/tokens?limit=%d", url.PathEscape(accountID), MIRROR_PAGE_LIMIT)
	err := m.get(ctx, path, &page)
	return page.Tokens, err
}

func (m Mirror) Associated(ctx context.Context, accountID, tokenID string) (bool, error) {
	balances, err := m.TokenBalances(ctx, accountID)
	if err != nil {
		return false, err
	}
	for _, b := range balances {
		if b.TokenID == tokenID {
			return true, nil
		}
	}
	return false, nil
}

const RESULT_SUCCESS = "SUCCESS"

// ContractResult returns the EVM tx result ("SUCCESS" or a revert code); ErrNotFound if it never landed.
func (m Mirror) ContractResult(ctx context.Context, txHash string) (string, error) {
	var res struct {
		Result string `json:"result"`
	}
	err := m.get(ctx, "/api/v1/contracts/results/"+url.PathEscape(txHash), &res)
	return res.Result, err
}

type transfer struct {
	TokenID string `json:"token_id"`
	Account string `json:"account"`
	Amount  int64  `json:"amount"`
}

type mirrorTx struct {
	Transfers      []transfer `json:"transfers"`
	TokenTransfers []transfer `json:"token_transfers"`
}

// Credits sums what payer sent account in tokenID ("" = HBAR) after since.
// ponytail: first page only (100 txs); paginate if the account gets busier.
func (m Mirror) Credits(ctx context.Context, accountID, tokenID, payer string, since time.Time) (*big.Int, error) {
	var page struct {
		Transactions []mirrorTx `json:"transactions"`
	}
	q := url.Values{"account.id": {accountID}, "timestamp": {fmt.Sprintf("gt:%d.%09d", since.Unix(), since.Nanosecond())},
		"order": {"asc"}, "limit": {fmt.Sprint(MIRROR_PAGE_LIMIT)}}
	if err := m.get(ctx, "/api/v1/transactions?"+q.Encode(), &page); err != nil {
		return nil, err
	}
	total := new(big.Int)
	for _, tx := range page.Transactions {
		total.Add(total, big.NewInt(paidBy(tx, accountID, tokenID, payer)))
	}
	return total, nil
}

func paidBy(tx mirrorTx, accountID, tokenID, payer string) int64 {
	legs := tx.Transfers
	if tokenID != "" {
		legs = tx.TokenTransfers
	}
	var paid bool
	var credit int64
	for _, t := range legs {
		switch {
		case t.TokenID != tokenID && tokenID != "":
		case t.Account == payer && t.Amount < 0:
			paid = true
		case t.Account == accountID && t.Amount > 0:
			credit += t.Amount
		}
	}
	if !paid {
		return 0
	}
	return credit
}

// Public mirror nodes throttle per IP, so 429s back off instead of failing the trade.
func (m Mirror) get(ctx context.Context, path string, out any) error {
	var err error
	for attempt := range MIRROR_RETRIES {
		if err = m.getOnce(ctx, path, out); !errors.Is(err, ErrRateLimited) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(MIRROR_BACKOFF << attempt):
		}
	}
	return err
}

func (m Mirror) getOnce(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.BaseURL+path, nil)
	if err != nil {
		return fmt.Errorf("hedera: mirror request: %w", err)
	}
	resp, err := m.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("hedera: mirror %s: %w", path, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(resp.Body).Decode(out)
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusTooManyRequests:
		return ErrRateLimited
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, MAX_ERROR_BODY))
	return fmt.Errorf("hedera: mirror %s: status %d: %s", path, resp.StatusCode, body)
}
