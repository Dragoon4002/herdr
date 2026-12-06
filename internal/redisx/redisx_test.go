package redisx

import (
	"context"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/redisx/redistest"
)

func TestChannelNames(t *testing.T) {
	cases := map[string]string{
		TickChannel("saucerswap", "HBAR"):      "tick.saucerswap.HBAR",
		BookChannel("saucerswap", "HBAR-USDC"): "book.saucerswap.HBAR-USDC",
		FundingChannel("binance", "HBARUSDT"):  "funding.binance.HBARUSDT",
		PriceKey("sodax", "NVDA"):              "px:sodax:NVDA",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q want %q", got, want)
		}
	}
}

func TestPublishTickSetsFreshPriceAndBroadcasts(t *testing.T) {
	client := redistest.Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	sub := SubscribeTicks(ctx, client, "*", "HBAR")
	defer sub.Close()

	tick := Tick{Asset: "HBAR", Venue: "saucerswap", Px: "0.0912", TS: time.Now().UTC().Truncate(time.Millisecond), Src: "quoter"}
	if err := PublishTick(ctx, client, tick); err != nil {
		t.Fatal(err)
	}

	got, err := sub.Next(ctx)
	if err != nil || got != tick {
		t.Fatalf("Next = %+v, %v", got, err)
	}
	latest, err := LatestPrice(ctx, client, "saucerswap", "HBAR")
	if err != nil || latest != tick {
		t.Fatalf("LatestPrice = %+v, %v", latest, err)
	}
	ttl := client.TTL(ctx, PriceKey("saucerswap", "HBAR")).Val()
	if ttl <= 0 || ttl > PRICE_TTL {
		t.Fatalf("ttl %v", ttl)
	}
}

func TestMissingPriceIsStale(t *testing.T) {
	client := redistest.Start(t)
	if _, err := LatestPrice(context.Background(), client, "sodax", "NVDA"); err != ErrStale {
		t.Fatalf("err = %v, want ErrStale", err)
	}
}

func TestRateLimiter(t *testing.T) {
	client := redistest.Start(t)
	ctx := context.Background()
	limiter := RateLimiter{Client: client, Provider: "sodax", Limit: 2, Window: time.Minute}

	for i := range 2 {
		if ok, err := limiter.Allow(ctx); err != nil || !ok {
			t.Fatalf("call %d blocked: %v", i, err)
		}
	}
	if ok, _ := limiter.Allow(ctx); ok {
		t.Fatal("third call should be limited")
	}
}
