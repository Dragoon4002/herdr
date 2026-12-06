package sodax

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func intentServer(t *testing.T, mux *http.ServeMux) *Client {
	t.Helper()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, APIKey: "k", HTTP: srv.Client()}
}

func TestDeadlineAndAllowance(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/swaps/deadline", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("offsetSeconds") != "600" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"deadline":"1790835277"}`))
	})
	mux.HandleFunc("POST /v1/swaps/allowance/check", func(w http.ResponseWriter, r *http.Request) {
		var p IntentParams
		_ = json.NewDecoder(r.Body).Decode(&p)
		_, _ = w.Write([]byte(`{"valid":` + map[bool]string{true: "true", false: "false"}[p.InputAmount == "1"] + `}`))
	})
	c := intentServer(t, mux)
	ctx := context.Background()
	d, err := c.Deadline(ctx, 10*time.Minute)
	if err != nil || d != "1790835277" {
		t.Fatalf("deadline %q %v", d, err)
	}
	if ok, _ := c.AllowanceValid(ctx, IntentParams{InputAmount: "1"}); !ok {
		t.Fatal("allowance should be valid")
	}
	if ok, _ := c.AllowanceValid(ctx, IntentParams{InputAmount: "2"}); ok {
		t.Fatal("allowance should be invalid")
	}
}

func TestCreateIntentKeepsIntentVerbatim(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/swaps/intents", func(w http.ResponseWriter, r *http.Request) {
		var p map[string]any
		_ = json.NewDecoder(r.Body).Decode(&p)
		if p["srcChainKey"] != HEDERA_CHAIN_KEY || p["solver"] != NATIVE_ADDRESS || p["data"] != "0x" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"tx":{"from":"0xa","to":"0xb","value":"0x10","data":"0xdead"},
			"intent":{"intentId":"7","extra":"kept"},"relayData":{"address":"0xr","payload":"0xpay"}}`))
	})
	c := intentServer(t, mux)
	created, err := c.CreateIntent(context.Background(), NewHederaIntent("0xin", "0xout", "100", "99", "123", "0xme"))
	if err != nil {
		t.Fatal(err)
	}
	if string(created.Intent) != `{"intentId":"7","extra":"kept"}` || created.RelayData.Payload != "0xpay" {
		t.Fatalf("created %+v", created)
	}
	if v, _ := created.Tx.ValueWei(); v.Int64() != 16 {
		t.Fatalf("value %v", v)
	}
}

func TestEVMTxValueFormats(t *testing.T) {
	for raw, want := range map[string]int64{`"0x10"`: 16, `"16"`: 16, `16`: 16, `null`: 0, `""`: 0} {
		tx := EVMTx{Value: json.RawMessage(raw)}
		got, err := tx.ValueWei()
		if err != nil || got.Int64() != want {
			t.Errorf("%s: %v %v", raw, got, err)
		}
	}
}

func TestSubmitAndStatus(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/swaps/submit-tx", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":{"status":"duplicate","message":"ok"}}`))
	})
	mux.HandleFunc("GET /v1/swaps/submit-tx/status", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("srcChainKey") != HEDERA_CHAIN_KEY {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"status":"failed","userMessage":"no liquidity","intentCancelled":false}}`))
	})
	mux.HandleFunc("POST /v1/swaps/intents/cancel", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tx":{"to":"0xc","data":"0x01"}}`))
	})
	c := intentServer(t, mux)
	ctx := context.Background()
	status, err := c.SubmitTx(ctx, SubmitRequest{TxHash: "0xh", SrcChainKey: HEDERA_CHAIN_KEY})
	if err != nil || status != "duplicate" {
		t.Fatalf("submit %q %v", status, err)
	}
	st, err := c.TxStatus(ctx, "0xh")
	if err != nil || st.Status != StatusFailed || st.UserMessage != "no liquidity" || st.IntentCancelled {
		t.Fatalf("status %+v %v", st, err)
	}
	tx, err := c.CancelIntentTx(ctx, json.RawMessage(`{"intentId":"7"}`))
	if err != nil || tx.To != "0xc" {
		t.Fatalf("cancel %+v %v", tx, err)
	}
}

func TestSubmitRateLimited(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/swaps/submit-tx", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	})
	c := intentServer(t, mux)
	if _, err := c.SubmitTx(context.Background(), SubmitRequest{}); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err %v", err)
	}
}
