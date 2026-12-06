package marketdata

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/snehendu098/herdr/internal/redisx"
)

const (
	HYPERLIQUID_WS_URL  = "wss://api.hyperliquid.xyz/ws"
	SRC_WS              = "ws"
	WS_FLUSH_INTERVAL   = 500 * time.Millisecond
	WS_PING_INTERVAL    = 30 * time.Second
	WS_IDLE_TIMEOUT     = 60 * time.Second
	WS_LIVE_WINDOW      = 10 * time.Second
	WS_MIN_BACKOFF      = 500 * time.Millisecond
	WS_MAX_BACKOFF      = 30 * time.Second
	WS_CHANNEL_BBO      = "bbo"
	WS_CHANNEL_ASSETCTX = "activeAssetCtx"
)

// HTokenStream streams h-token mids from the Hyperliquid WebSocket, coalesced to one tick per asset per flush.
type HTokenStream struct {
	URL      string
	Tokens   []HToken
	Publish  func(context.Context, redisx.Tick) error
	Flush    time.Duration
	lastSeen atomic.Int64
}

func (s *HTokenStream) Live() bool {
	return time.Since(time.Unix(0, s.lastSeen.Load())) < WS_LIVE_WINDOW
}

func (s *HTokenStream) Run(ctx context.Context) {
	backoff := WS_MIN_BACKOFF
	for ctx.Err() == nil {
		started := time.Now()
		err := s.session(ctx)
		if ctx.Err() != nil {
			return
		}
		slog.Warn("marketdata: hyperliquid ws down", "err", err)
		// A session that stayed up long enough was healthy, so the next retry starts fast again.
		if time.Since(started) > WS_MAX_BACKOFF {
			backoff = WS_MIN_BACKOFF
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, WS_MAX_BACKOFF)
	}
}

func (s *HTokenStream) session(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, s.URL, nil)
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	if err := s.subscribe(ctx, conn); err != nil {
		return err
	}
	buf := &quoteBuffer{}
	go s.flushEvery(ctx, buf)
	go keepAlive(ctx, conn)
	return s.read(ctx, conn, buf)
}

// bbo gives sub-second mids on active books; activeAssetCtx is a ~1 Hz heartbeat for quiet ones.
func (s *HTokenStream) subscribe(ctx context.Context, conn *websocket.Conn) error {
	for _, tok := range s.Tokens {
		if tok.Source == "" {
			continue
		}
		for _, channel := range []string{WS_CHANNEL_BBO, WS_CHANNEL_ASSETCTX} {
			sub := map[string]any{"method": "subscribe", "subscription": map[string]string{"type": channel, "coin": tok.Source}}
			if err := wsjson.Write(ctx, conn, sub); err != nil {
				return err
			}
		}
	}
	return nil
}

// Hyperliquid drops connections silent for 60 s, so an idle read means the link is dead.
func (s *HTokenStream) read(ctx context.Context, conn *websocket.Conn, buf *quoteBuffer) error {
	for {
		readCtx, cancel := context.WithTimeout(ctx, WS_IDLE_TIMEOUT)
		_, msg, err := conn.Read(readCtx)
		cancel()
		if err != nil {
			return err
		}
		if coin, px, ok := parseQuote(msg); ok {
			buf.put(coin, px)
			s.lastSeen.Store(time.Now().UnixNano())
		}
	}
}

func keepAlive(ctx context.Context, conn *websocket.Conn) {
	ticker := time.NewTicker(WS_PING_INTERVAL)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := wsjson.Write(ctx, conn, map[string]string{"method": "ping"}); err != nil {
			conn.CloseNow()
			return
		}
	}
}

func (s *HTokenStream) flushEvery(ctx context.Context, buf *quoteBuffer) {
	ticker := time.NewTicker(cmp.Or(s.Flush, WS_FLUSH_INTERVAL))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		s.publish(ctx, buf.take())
	}
}

func (s *HTokenStream) publish(ctx context.Context, quotes map[string]string) {
	now := time.Now().UTC()
	for _, tok := range s.Tokens {
		px, ok := quotes[tok.Source]
		if !ok {
			continue
		}
		tick := redisx.Tick{Asset: tok.Symbol, Venue: VenueHyperliquid, Px: px, TS: now, Src: SRC_WS}
		if err := s.Publish(ctx, tick); err != nil && ctx.Err() == nil {
			slog.Warn("marketdata: publish ws tick", "asset", tok.Symbol, "err", err)
		}
	}
}

// quoteBuffer keeps only the latest px per coin between flushes.
type quoteBuffer struct {
	mu      sync.Mutex
	pending map[string]string
}

func (b *quoteBuffer) put(coin, px string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pending == nil {
		b.pending = map[string]string{}
	}
	b.pending[coin] = px
}

func (b *quoteBuffer) take() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	quotes := b.pending
	b.pending = nil
	return quotes
}

type wsMessage struct {
	Channel string          `json:"channel"`
	Data    json.RawMessage `json:"data"`
}

type wsBBO struct {
	Coin string                  `json:"coin"`
	BBO  [2]*struct{ Px string } `json:"bbo"`
}

type wsAssetCtx struct {
	Coin string `json:"coin"`
	Ctx  struct {
		MidPx  string `json:"midPx"`
		MarkPx string `json:"markPx"`
	} `json:"ctx"`
}

func parseQuote(raw []byte) (coin, px string, ok bool) {
	var msg wsMessage
	if json.Unmarshal(raw, &msg) != nil {
		return "", "", false
	}
	switch msg.Channel {
	case WS_CHANNEL_BBO:
		return parseBBO(msg.Data)
	case WS_CHANNEL_ASSETCTX:
		return parseAssetCtx(msg.Data)
	}
	return "", "", false
}

func parseBBO(data json.RawMessage) (string, string, bool) {
	var book wsBBO
	if json.Unmarshal(data, &book) != nil || book.BBO[0] == nil || book.BBO[1] == nil {
		return "", "", false
	}
	bid, okBid := new(big.Rat).SetString(book.BBO[0].Px)
	ask, okAsk := new(big.Rat).SetString(book.BBO[1].Px)
	if !okBid || !okAsk {
		return "", "", false
	}
	mid, ok := positiveDecimal(decimalString(bid.Add(bid, ask).Quo(bid, big.NewRat(2, 1))))
	return book.Coin, mid, ok && book.Coin != ""
}

// midPx is null on an empty book; the mark is the next best price.
func parseAssetCtx(data json.RawMessage) (string, string, bool) {
	var asset wsAssetCtx
	if json.Unmarshal(data, &asset) != nil {
		return "", "", false
	}
	px, ok := positiveDecimal(cmp.Or(asset.Ctx.MidPx, asset.Ctx.MarkPx))
	return asset.Coin, px, ok && asset.Coin != ""
}
