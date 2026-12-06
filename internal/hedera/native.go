package hedera

import (
	"context"
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	hiero "github.com/hiero-ledger/hiero-sdk-go/v2/sdk"
)

const TOPIC_MEMO = "herdr audit log"

// Native txs share the signer lock with EVM broadcasts so one key never has two txs in flight.
type Native struct {
	client *hiero.Client
	signer common.Address
}

func NewNative(accountID string, pub hiero.PublicKey, signer hiero.TransactionSigner) (*Native, error) {
	id, err := hiero.AccountIDFromString(accountID)
	if err != nil {
		return nil, fmt.Errorf("hedera: account id: %w", err)
	}
	client := hiero.ClientForMainnet()
	client.SetOperatorWith(id, pub, signer)
	return &Native{client: client, signer: common.HexToAddress(pub.ToEvmAddress())}, nil
}

func (n *Native) Close() error { return n.client.Close() }

// Each association costs HBAR, so callers pass only tokens the mirror node shows as missing.
func (n *Native) Associate(ctx context.Context, accountID string, tokenIDs []string) error {
	account, err := hiero.AccountIDFromString(accountID)
	if err != nil {
		return fmt.Errorf("hedera: account id: %w", err)
	}
	ids, err := parseTokenIDs(tokenIDs)
	if err != nil {
		return err
	}
	defer LockSigner(n.signer)()
	tx, err := hiero.NewTokenAssociateTransaction().SetAccountID(account).SetTokenIDs(ids...).FreezeWith(n.client)
	if err != nil {
		return fmt.Errorf("hedera: freeze associate: %w", err)
	}
	return n.confirm(ctx, func() (hiero.TransactionResponse, error) { return tx.Execute(n.client) })
}

func (n *Native) CreateTopic(ctx context.Context) (string, error) {
	defer LockSigner(n.signer)()
	pub := n.client.GetOperatorPublicKey()
	resp, err := hiero.NewTopicCreateTransaction().SetTopicMemo(TOPIC_MEMO).SetSubmitKey(pub).Execute(n.client)
	if err != nil {
		return "", fmt.Errorf("hedera: create topic: %w", err)
	}
	receipt, err := resp.GetReceipt(n.client)
	if err != nil || receipt.TopicID == nil {
		return "", fmt.Errorf("hedera: topic receipt: %w", errors.Join(err, ctx.Err()))
	}
	return receipt.TopicID.String(), nil
}

func (n *Native) SubmitMessage(ctx context.Context, topicID string, message []byte) (uint64, string, error) {
	topic, err := hiero.TopicIDFromString(topicID)
	if err != nil {
		return 0, "", fmt.Errorf("hedera: topic id: %w", err)
	}
	defer LockSigner(n.signer)()
	resp, err := hiero.NewTopicMessageSubmitTransaction().SetTopicID(topic).SetMessage(message).Execute(n.client)
	if err != nil {
		return 0, "", fmt.Errorf("hedera: submit message: %w", err)
	}
	receipt, err := resp.GetReceipt(n.client)
	if err != nil {
		return 0, "", fmt.Errorf("hedera: message receipt: %w", errors.Join(err, ctx.Err()))
	}
	return receipt.TopicSequenceNumber, resp.TransactionID.String(), nil
}

func (n *Native) confirm(ctx context.Context, execute func() (hiero.TransactionResponse, error)) error {
	resp, err := execute()
	if err != nil {
		return fmt.Errorf("hedera: execute: %w", err)
	}
	if _, err := resp.GetReceipt(n.client); err != nil {
		return fmt.Errorf("hedera: receipt: %w", errors.Join(err, ctx.Err()))
	}
	return nil
}

func parseTokenIDs(ids []string) ([]hiero.TokenID, error) {
	parsed := make([]hiero.TokenID, 0, len(ids))
	for _, id := range ids {
		tokenID, err := hiero.TokenIDFromString(id)
		if err != nil {
			return nil, fmt.Errorf("hedera: token id %q: %w", id, err)
		}
		parsed = append(parsed, tokenID)
	}
	return parsed, nil
}
