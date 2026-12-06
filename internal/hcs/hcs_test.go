package hcs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEncodeIsCompactAndUnescaped(t *testing.T) {
	got, err := Encode(map[string]any{"t": "px", "note": "a<b & ü"})
	if err != nil || string(got) != `{"note":"a<b & ü","t":"px"}` {
		t.Fatalf("got %s %v", got, err)
	}
}

func TestEncodeTrimsSummaryToFit(t *testing.T) {
	msg := struct {
		T       string  `json:"t"`
		Conf    float64 `json:"conf"`
		Summary string  `json:"summary"`
	}{"decision", 0.72, strings.Repeat("ü\"", 600)}
	got, err := Encode(msg)
	if err != nil || len(got) > MAX_MESSAGE_BYTES || len(got) < MAX_MESSAGE_BYTES-8 {
		t.Fatalf("len %d err %v", len(got), err)
	}
	var back map[string]any
	if err := json.Unmarshal(got, &back); err != nil || back["conf"] != 0.72 || !strings.HasSuffix(back["summary"].(string), ELLIPSIS) {
		t.Fatalf("decoded %v %v", back, err)
	}
}

func TestEncodeRejectsOversizeWithoutSummary(t *testing.T) {
	if _, err := Encode(map[string]string{"x": strings.Repeat("a", 2000)}); err != ErrTooLarge {
		t.Fatalf("err %v", err)
	}
}

func TestParseMessages(t *testing.T) {
	body := `{"messages":[
		{"consensus_timestamp":"1733500000.1","message":"eyJ0IjoicHgifQ==","payer_account_id":"0.0.9","sequence_number":2},
		{"consensus_timestamp":"1733499999.1","message":"aGVsbG8=","payer_account_id":"0.0.9","sequence_number":1}],"links":{"next":null}}`
	got, err := parseMessages(strings.NewReader(body))
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v %v", got, err)
	}
	if got[0].Seq != 2 || string(got[0].Body) != `{"t":"px"}` || got[0].Payer != "0.0.9" || string(got[1].Body) != `"hello"` {
		t.Fatalf("got %+v", got)
	}
}

func TestMessagesAndOperatorLookupHitMirror(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/topics/0.0.5/messages" || r.URL.Query().Get("order") != "desc" || r.URL.Query().Get("limit") != "3" {
			t.Errorf("path %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"messages":[]}`))
	}))
	defer srv.Close()
	c, err := New(context.Background(), Config{MirrorURL: srv.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.Messages(context.Background(), "0.0.5", 3); err != nil || len(got) != 0 {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestNoKeyClientPublishesNothing(t *testing.T) {
	c, _ := New(context.Background(), Config{})
	if err := c.Publish(context.Background(), "0.0.1", map[string]string{"t": "px"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateTopic("memo"); err != ErrNoOperator {
		t.Fatalf("err %v", err)
	}
}

func TestOperatorAccountFromMirror(t *testing.T) {
	key := "0x" + strings.Repeat("11", 32)
	// Address of private key 0x11…11, derived when HERDR_OPERATOR_EVM is unset.
	const keyEVM = "0x19e7e376e7c213b7e7e7e46cc70a5dd086daff2a"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/accounts/"+keyEVM {
			t.Errorf("path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"account":"0.0.4242","evm_address":"0x5262"}`))
	}))
	defer srv.Close()
	c, err := New(context.Background(), Config{MirrorURL: srv.URL, OperatorKey: key})
	if err != nil || c.Account() != "0.0.4242" {
		t.Fatalf("account %q err %v", c.Account(), err)
	}
	_ = c.Close()
}

func TestClampMemoFitsHederaLimit(t *testing.T) {
	long := strings.Repeat("u", 150)
	if got := ClampMemo(long); len(got) != MAX_MEMO_BYTES {
		t.Fatalf("len %d", len(got))
	}
	if got := ClampMemo("short"); got != "short" {
		t.Fatalf("got %q", got)
	}
}
