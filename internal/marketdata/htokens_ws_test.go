package marketdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/snehendu098/herdr/internal/redisx"
)

func TestParseQuote(t *testing.T) {
	cases := []struct{ name, raw, coin, px string }{
		{"bbo mid", `{"channel":"bbo","data":{"coin":"BTC","time":1,"bbo":[{"px":"45175.0","sz":"1","n":3},{"px":"45176.0","sz":"8","n":21}]}}`, "BTC", "45175.5"},
		{"ctx mid", `{"channel":"activeAssetCtx","data":{"coin":"xyz:NVDA","ctx":{"markPx":"134.87","midPx":"134.865"}}}`, "xyz:NVDA", "134.865"},
		{"ctx mark when no mid", `{"channel":"activeAssetCtx","data":{"coin":"xyz:NVDA","ctx":{"markPx":"134.87","midPx":null}}}`, "xyz:NVDA", "134.87"},
		{"one-sided book", `{"channel":"bbo","data":{"coin":"BTC","bbo":[null,{"px":"1","sz":"1","n":1}]}}`, "", ""},
		{"ack", `{"channel":"subscriptionResponse","data":{"method":"subscribe"}}`, "", ""},
		{"pong", `{"channel":"pong"}`, "", ""},
		{"garbage", `not json`, "", ""},
	}
	for _, tc := range cases {
		coin, px, ok := parseQuote([]byte(tc.raw))
		if coin != tc.coin || px != tc.px || ok != (tc.coin != "") {
			t.Errorf("%s: got %q %q %v", tc.name, coin, px, ok)
		}
	}
}

type tickLog struct {
	mu    sync.Mutex
	ticks []redisx.Tick
}

func (l *tickLog) publish(_ context.Context, tick redisx.Tick) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ticks = append(l.ticks, tick)
	return nil
}

func (l *tickLog) snapshot() []redisx.Tick {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]redisx.Tick(nil), l.ticks...)
}

// Each connection gets a burst of BTC quotes and one NVDA quote, then the server hangs up to force a reconnect.
func burstServer(t *testing.T, subs *atomic.Int32, dials *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		dials.Add(1)
		for range 2 * 12 {
			if _, msg, err := conn.Read(r.Context()); err != nil || !strings.Contains(string(msg), `"subscribe"`) {
				return
			}
			subs.Add(1)
		}
		for _, px := range []string{"100", "101", "102"} {
			_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"channel":"bbo","data":{"coin":"BTC","bbo":[{"px":"`+px+`"},{"px":"`+px+`"}]}}`))
		}
		_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"channel":"activeAssetCtx","data":{"coin":"xyz:NVDA","ctx":{"midPx":"135"}}}`))
		time.Sleep(300 * time.Millisecond)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestHTokenStreamCoalescesAndReconnects(t *testing.T) {
	var subs, dials atomic.Int32
	srv := burstServer(t, &subs, &dials)
	log := &tickLog{}
	stream := &HTokenStream{URL: "ws" + strings.TrimPrefix(srv.URL, "http"), Tokens: defaultHTokens, Publish: log.publish, Flush: 100 * time.Millisecond}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	go stream.Run(ctx)
	time.Sleep(250 * time.Millisecond)
	first := pricesByAsset(log.snapshot())
	if got := len(log.snapshot()); got != 2 || first["hBTC"] != "102" || first["hNVDA"] != "135" {
		t.Fatalf("want one coalesced tick per asset, got %d: %+v", got, log.snapshot())
	}
	if !stream.Live() || subs.Load() != 24 {
		t.Fatalf("live %v subs %d", stream.Live(), subs.Load())
	}
	<-ctx.Done()
	if dials.Load() < 2 {
		t.Fatalf("no reconnect, dials %d", dials.Load())
	}
}

func TestHTokenFeedOnlyPricesStableWhileStreamLive(t *testing.T) {
	feed := HTokenFeed{Tokens: defaultHTokens, Live: func() bool { return true }}
	ticks, err := feed.Ticks(context.Background(), nil)
	if err != nil || len(ticks) != 1 || ticks[0].Asset != HUSDC {
		t.Fatalf("ticks %+v err %v", ticks, err)
	}
}
