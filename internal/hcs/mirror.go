package hcs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const MAX_MIRROR_BODY = 4 << 20

type Message struct {
	Seq                int64           `json:"sequence_number"`
	ConsensusTimestamp string          `json:"consensus_timestamp"`
	Payer              string          `json:"payer_account_id"`
	Body               json.RawMessage `json:"message"`
}

// Messages returns the newest messages first, decoded from the mirror's base64.
func (c *Client) Messages(ctx context.Context, topicID string, limit int) ([]Message, error) {
	target := fmt.Sprintf("%s/api/v1/topics/%s/messages?order=desc&limit=%d", c.mirror, url.PathEscape(topicID), limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("hcs: mirror request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("hcs: mirror: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("hcs: mirror topic %s: status %d", topicID, resp.StatusCode)
	}
	return parseMessages(io.LimitReader(resp.Body, MAX_MIRROR_BODY))
}

func parseMessages(r io.Reader) ([]Message, error) {
	var page struct {
		Messages []struct {
			Message
			Base64 []byte `json:"message"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(r).Decode(&page); err != nil {
		return nil, fmt.Errorf("hcs: mirror decode: %w", err)
	}
	out := make([]Message, len(page.Messages))
	for i, m := range page.Messages {
		out[i] = m.Message
		out[i].Body = rawOrString(m.Base64)
	}
	return out, nil
}

// Non-JSON payloads (other publishers share topics) are kept as a JSON string.
func rawOrString(b []byte) json.RawMessage {
	if json.Valid(b) {
		return b
	}
	quoted, _ := json.Marshal(string(b))
	return quoted
}
