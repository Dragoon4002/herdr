package relay

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/snehendu098/herdr/internal/events"
)

const (
	CONSUMER          = "hcs-relay"
	STAGE_VERDICT     = "verdict"
	STATUS_DONE       = "done"
	MESSAGE_VERSION   = 1
	SUMMARY_MAX_RUNES = 280
)

type Publisher interface {
	Publish(ctx context.Context, topicID string, msg any) error
}

// Fund is the executor's active fund; an empty DecisionsTopic means none is live yet.
type Fund struct {
	Vault          string `json:"vault"`
	UAID           string `json:"uaid"`
	DecisionsTopic string `json:"decisionsTopic"`
}

type Decision struct {
	ID        int64           `json:"id"`
	Asset     string          `json:"asset"`
	Verdict   string          `json:"verdict"`
	Reports   json.RawMessage `json:"reports"`
	Debate    json.RawMessage `json:"debate"`
	CreatedAt time.Time       `json:"-"`
}

type DecisionMessage struct {
	T       string   `json:"t"`
	V       int      `json:"v"`
	UAID    string   `json:"uaid"`
	Fund    string   `json:"fund"`
	ID      string   `json:"id"`
	Asset   string   `json:"asset"`
	Verdict string   `json:"verdict"`
	Conf    float64  `json:"conf"`
	PUp     *float64 `json:"pUp,omitempty"`
	Summary string   `json:"summary"`
	Hash    string   `json:"hash"`
	TS      int64    `json:"ts"`
}

type Relay struct {
	HCS        Publisher
	ActiveFund func(ctx context.Context) (Fund, error)
	Decision   func(ctx context.Context, id int64) (Decision, error)
}

// Handle publishes each committee verdict once; errors leave the event for the next drain.
func (r *Relay) Handle(ctx context.Context, e events.Event) error {
	var step struct {
		DecisionID int64  `json:"decision_id"`
		Stage      string `json:"stage"`
		Status     string `json:"status"`
	}
	if err := json.Unmarshal(e.Payload, &step); err != nil || step.Stage != STAGE_VERDICT || step.Status != STATUS_DONE {
		return nil
	}
	fund, err := r.ActiveFund(ctx)
	if err != nil || fund.DecisionsTopic == "" {
		return err
	}
	d, err := r.Decision(ctx, step.DecisionID)
	if err != nil {
		return err
	}
	if err := r.HCS.Publish(ctx, fund.DecisionsTopic, Message(fund, d)); err != nil {
		return err
	}
	slog.Info("hcs: decision published", "decision", d.ID, "topic", fund.DecisionsTopic)
	return nil
}

func Message(f Fund, d Decision) DecisionMessage {
	pm, pUp := committeeView(d.Reports)
	return DecisionMessage{
		T: "decision", V: MESSAGE_VERSION, UAID: f.UAID, Fund: f.Vault, ID: strconv.FormatInt(d.ID, 10), Asset: d.Asset,
		Verdict: d.Verdict, Conf: unitConfidence(pm.Confidence), PUp: pUp, Summary: summaryOf(pm), Hash: Hash(d), TS: d.CreatedAt.Unix(),
	}
}

type pmVerdict struct {
	Confidence float64 `json:"confidence"`
	Rationale  string  `json:"rationale"`
	Summary    string  `json:"summary"`
}

func committeeView(reports json.RawMessage) (pmVerdict, *float64) {
	var r struct {
		PM       pmVerdict `json:"pm"`
		Forecast struct {
			PUp *float64 `json:"p_up"`
		} `json:"forecast"`
	}
	_ = json.Unmarshal(reports, &r)
	return r.PM, r.Forecast.PUp
}

// The committee scores 0-100; the wire format is a 0-1 probability.
func unitConfidence(c float64) float64 {
	if c > 1 {
		return c / 100
	}
	return c
}

func summaryOf(pm pmVerdict) string {
	text := strings.Join(strings.Fields(cmp.Or(pm.Summary, pm.Rationale)), " ")
	if utf8.RuneCountInString(text) <= SUMMARY_MAX_RUNES {
		return text
	}
	return string([]rune(text)[:SUMMARY_MAX_RUNES])
}

// Hash commits to the full stored decision so investors can verify it against GET /decisions/{id}.
func Hash(d Decision) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	d.Reports, d.Debate = orNull(d.Reports), orNull(d.Debate)
	if err := enc.Encode(d); err != nil {
		return ""
	}
	sum := sha256.Sum256(bytes.TrimRight(buf.Bytes(), "\n"))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func orNull(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
}
