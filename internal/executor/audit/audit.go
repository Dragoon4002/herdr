package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

const (
	SCHEMA_VERSION = 1
	// HCS rejects single-chunk messages above 1024 bytes; we never chunk so each record is one message.
	MAX_MESSAGE_BYTES = 1024
	HASHSCAN_TX_URL   = "https://hashscan.io/mainnet/transaction/"
	TRUNCATION_MARK   = "…"
)

var ErrTooLarge = errors.New("audit: record exceeds one HCS message")

type Publisher interface {
	CreateTopic(ctx context.Context) (string, error)
	SubmitMessage(ctx context.Context, topicID string, message []byte) (uint64, string, error)
}

type Record struct {
	V                int        `json:"v"`
	TS               time.Time  `json:"ts"`
	Mode             trade.Mode `json:"mode"`
	DecisionID       *int64     `json:"decision_id"`
	Trigger          string     `json:"trigger,omitempty"`
	InputsHash       string     `json:"inputs_hash,omitempty"`
	Verdict          string     `json:"verdict,omitempty"`
	CommitteeSummary string     `json:"committee_summary,omitempty"`
	RiskResult       any        `json:"risk_result,omitempty"`
	Action           any        `json:"action,omitempty"`
	TxID             string     `json:"tx_id,omitempty"`
}

type Entry struct {
	Seq         int64  `json:"seq"`
	TopicID     string `json:"topic_id"`
	TxID        string `json:"tx_id"`
	HashscanURL string `json:"hashscan_url"`
}

type Log struct {
	DB        *pgxpool.Pool
	Publisher func() (Publisher, error)
	topicMu   sync.Mutex
}

func HashInputs(v any) string {
	body, _ := json.Marshal(v)
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func (l *Log) Write(ctx context.Context, rec Record) (Entry, error) {
	pub, err := l.Publisher()
	if err != nil {
		return Entry{}, err
	}
	topic, err := l.ensureTopic(ctx, pub)
	if err != nil {
		return Entry{}, err
	}
	body, err := encode(rec)
	if err != nil {
		return Entry{}, err
	}
	seq, txID, err := pub.SubmitMessage(ctx, topic, body)
	if err != nil {
		return Entry{}, fmt.Errorf("audit: submit: %w", err)
	}
	entry := Entry{Seq: int64(seq), TopicID: topic, TxID: txID, HashscanURL: HASHSCAN_TX_URL + txID}
	return entry, l.store(ctx, entry, rec.DecisionID, body)
}

func (l *Log) ensureTopic(ctx context.Context, pub Publisher) (string, error) {
	l.topicMu.Lock()
	defer l.topicMu.Unlock()
	topic, ok, err := policy.GetState(ctx, l.DB, policy.StateHCSTopic)
	if err != nil || ok {
		return topic, err
	}
	if topic, err = pub.CreateTopic(ctx); err != nil {
		return "", fmt.Errorf("audit: create topic: %w", err)
	}
	return topic, policy.SetState(ctx, l.DB, policy.StateHCSTopic, topic)
}

func encode(rec Record) ([]byte, error) {
	rec.V = SCHEMA_VERSION
	if rec.TS.IsZero() {
		rec.TS = time.Now().UTC()
	}
	body, err := json.Marshal(rec)
	if err != nil || len(body) <= MAX_MESSAGE_BYTES {
		return body, err
	}
	overflow := len(body) - MAX_MESSAGE_BYTES + len(TRUNCATION_MARK)
	if overflow >= len(rec.CommitteeSummary) {
		return nil, ErrTooLarge
	}
	cut := rec.CommitteeSummary[:len(rec.CommitteeSummary)-overflow]
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	rec.CommitteeSummary = cut + TRUNCATION_MARK
	return encode(rec)
}

func (l *Log) store(ctx context.Context, e Entry, decisionID *int64, body []byte) error {
	sum := sha256.Sum256(body)
	_, err := l.DB.Exec(ctx, `INSERT INTO exec.hcs_records (seq, topic_id, decision_id, payload_hash, tx_id)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`, e.Seq, e.TopicID, decisionID, hex.EncodeToString(sum[:]), e.TxID)
	if err != nil {
		return fmt.Errorf("audit: store: %w", err)
	}
	return nil
}

func Records(ctx context.Context, q policy.DBTX, decisionID *int64) ([]Entry, error) {
	rows, err := q.Query(ctx, `SELECT seq, topic_id, tx_id FROM exec.hcs_records
		WHERE $1::bigint IS NULL OR decision_id = $1 ORDER BY ts DESC, seq DESC LIMIT 200`, decisionID)
	if err != nil {
		return nil, fmt.Errorf("audit: records: %w", err)
	}
	entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		Seq     int64
		TopicID string
		TxID    string
	}])
	if err != nil {
		return nil, fmt.Errorf("audit: records: %w", err)
	}
	out := make([]Entry, len(entries))
	for i, e := range entries {
		out[i] = Entry{Seq: e.Seq, TopicID: e.TopicID, TxID: e.TxID, HashscanURL: HASHSCAN_TX_URL + e.TxID}
	}
	return out, nil
}
