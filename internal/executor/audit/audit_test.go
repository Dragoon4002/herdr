package audit

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

type fakeHCS struct {
	topics   int
	messages [][]byte
}

func (f *fakeHCS) CreateTopic(context.Context) (string, error) {
	f.topics++
	return "0.0.777", nil
}

func (f *fakeHCS) SubmitMessage(_ context.Context, topic string, msg []byte) (uint64, string, error) {
	f.messages = append(f.messages, msg)
	return uint64(len(f.messages)), "0.0.42@1765000000.000000001", nil
}

func TestWriteCreatesTopicOnceAndStoresRecord(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	fake := &fakeHCS{}
	log := Log{DB: pool, Publisher: func() (Publisher, error) { return fake, nil }}
	decision := int64(9)
	rec := Record{TS: time.Unix(1765000000, 0).UTC(), Mode: trade.Paper, DecisionID: &decision, Trigger: "monitor.fired",
		InputsHash: HashInputs(map[string]any{"asset": "HBAR"}), Verdict: "Buy", RiskResult: map[string]any{"passed": true}}
	for range 2 {
		if _, err := log.Write(ctx, rec); err != nil {
			t.Fatal(err)
		}
	}
	if fake.topics != 1 {
		t.Fatalf("topics created %d", fake.topics)
	}
	var payload map[string]any
	_ = json.Unmarshal(fake.messages[0], &payload)
	if payload["v"] != float64(SCHEMA_VERSION) || payload["mode"] != "paper" || payload["decision_id"] != float64(9) {
		t.Fatalf("payload %v", payload)
	}
	entries, err := Records(ctx, pool, &decision)
	if err != nil || len(entries) != 2 || entries[0].TopicID != "0.0.777" || !strings.Contains(entries[0].HashscanURL, "hashscan.io/mainnet") {
		t.Fatalf("entries %+v %v", entries, err)
	}
}

func TestOversizedSummaryIsTruncated(t *testing.T) {
	pool := exectest.Pool(t)
	fake := &fakeHCS{}
	log := Log{DB: pool, Publisher: func() (Publisher, error) { return fake, nil }}
	rec := Record{Mode: trade.Live, CommitteeSummary: strings.Repeat("bullish ", 500)}
	if _, err := log.Write(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	if len(fake.messages[0]) > MAX_MESSAGE_BYTES {
		t.Fatalf("message %d bytes", len(fake.messages[0]))
	}
}

func TestLockedWalletSurfaces(t *testing.T) {
	pool := exectest.Pool(t)
	locked := errors.New("locked")
	log := Log{DB: pool, Publisher: func() (Publisher, error) { return nil, locked }}
	if _, err := log.Write(context.Background(), Record{Mode: trade.Paper}); !errors.Is(err, locked) {
		t.Fatalf("err %v", err)
	}
}
