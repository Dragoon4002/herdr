package relay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/hcs"
)

type sent struct {
	topic string
	msg   any
}

type fakePublisher struct{ sent []sent }

func (f *fakePublisher) Publish(_ context.Context, topic string, msg any) error {
	f.sent = append(f.sent, sent{topic, msg})
	return nil
}

var fund = Fund{Vault: "0xVAULT", UAID: "uaid:aid:abc;uid=0", DecisionsTopic: "0.0.77"}

func decision(rationale string) Decision {
	return Decision{
		ID: 42, Asset: "hNVDA", Verdict: "Buy", CreatedAt: time.Unix(1733500000, 0),
		Reports: json.RawMessage(`{"pm": {"verdict": "Buy", "confidence": 72, "rationale": "` + rationale + `"}, "forecast": {"p_up": 0.71}}`),
		Debate:  json.RawMessage(`[{"speaker": "bull", "text": "up"}]`),
	}
}

func newRelay(pub *fakePublisher, f Fund) *Relay {
	return &Relay{
		HCS:        pub,
		ActiveFund: func(context.Context) (Fund, error) { return f, nil },
		Decision:   func(context.Context, int64) (Decision, error) { return decision("Strong   AI demand."), nil },
	}
}

func progress(stage, status string) events.Event {
	payload, _ := json.Marshal(map[string]any{"decision_id": 42, "stage": stage, "status": status, "summary": "Buy, 72% confident"})
	return events.Event{ID: 1, Type: events.CommitteeProgress, Payload: payload}
}

func TestVerdictBecomesDecisionMessage(t *testing.T) {
	pub := &fakePublisher{}
	if err := newRelay(pub, fund).Handle(context.Background(), progress(STAGE_VERDICT, STATUS_DONE)); err != nil {
		t.Fatal(err)
	}
	if len(pub.sent) != 1 || pub.sent[0].topic != "0.0.77" {
		t.Fatalf("sent %+v", pub.sent)
	}
	body, err := hcs.Encode(pub.sent[0].msg)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"t":"decision","v":1,"uaid":"uaid:aid:abc;uid=0","fund":"0xVAULT","id":"42","asset":"hNVDA","verdict":"Buy","conf":0.72,"pUp":0.71,"summary":"Strong AI demand.","hash":"` + Hash(decision("Strong   AI demand.")) + `","ts":1733500000}`
	if string(body) != want {
		t.Fatalf("got  %s\nwant %s", body, want)
	}
}

func TestNonVerdictStepsAndMissingFundAreSkipped(t *testing.T) {
	pub := &fakePublisher{}
	ctx := context.Background()
	_ = newRelay(pub, fund).Handle(ctx, progress("pm", STATUS_DONE))
	_ = newRelay(pub, fund).Handle(ctx, progress(STAGE_VERDICT, "started"))
	_ = newRelay(pub, Fund{}).Handle(ctx, progress(STAGE_VERDICT, STATUS_DONE))
	if len(pub.sent) != 0 {
		t.Fatalf("sent %+v", pub.sent)
	}
}

func TestSummaryCapsRationaleAt280Runes(t *testing.T) {
	msg := Message(fund, decision(strings.Repeat("é", 400)))
	if got := len([]rune(msg.Summary)); got != SUMMARY_MAX_RUNES {
		t.Fatalf("runes %d", got)
	}
}

func TestHashIgnoresJSONBWhitespace(t *testing.T) {
	a, b := decision("x"), decision("x")
	b.Debate = json.RawMessage(`[{"speaker":"bull","text":"up"}]`)
	if Hash(a) != Hash(b) || !strings.HasPrefix(Hash(a), "sha256:") {
		t.Fatalf("%s vs %s", Hash(a), Hash(b))
	}
}

func TestExecutorFund(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"vault":"0xV","uaid":"uaid:aid:x","decisionsTopic":"0.0.9","name":"Alpha"}`))
	}))
	defer srv.Close()
	get := ExecutorFund(srv.URL + "/")
	if f, err := get(context.Background()); err != nil || f != (Fund{"0xV", "uaid:aid:x", "0.0.9"}) {
		t.Fatalf("got %+v %v", f, err)
	}
	status = http.StatusNotFound
	if f, err := get(context.Background()); err != nil || f.DecisionsTopic != "" {
		t.Fatalf("404 got %+v %v", f, err)
	}
}
