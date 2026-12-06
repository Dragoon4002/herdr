package marketdata

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/redisx/redistest"
)

const (
	ethAddress   = "0x0000000000000000000000000000000000a4e7fa"
	bnusdAddress = "0x0000000000000000000000000000000000a0286a"
	usdcAddress  = "0x000000000000000000000000000000000006f89a"
	bnusdMinimum = "100000"
)

type fakeSodax struct {
	mu           sync.Mutex
	ethHasPath   bool
	outage       atomic.Bool
	key          atomic.Value
	keysSeen     sync.Map
	rateLimited  atomic.Int32
	inFlight     atomic.Int32
	maxInFlight  atomic.Int32
	amountsBySrc map[string][]string
}

func (f *fakeSodax) quote(w http.ResponseWriter, r *http.Request) {
	defer f.track()()
	f.keysSeen.Store(r.Header.Get("x-api-key"), true)
	var req struct{ TokenSrc, TokenDst, Amount string }
	_ = json.NewDecoder(r.Body).Decode(&req)
	f.mu.Lock()
	f.amountsBySrc[req.TokenSrc] = append(f.amountsBySrc[req.TokenSrc], req.Amount)
	ethHasPath := f.ethHasPath
	f.mu.Unlock()
	time.Sleep(5 * time.Millisecond)
	switch {
	case f.outage.Load():
		w.WriteHeader(http.StatusServiceUnavailable)
	case f.rateLimited.CompareAndSwap(0, 1):
		w.WriteHeader(http.StatusTooManyRequests)
	case !ethHasPath && (req.TokenSrc == ethAddress || req.TokenDst == ethAddress):
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"getQuote failed: No path was found between ` + req.TokenSrc + `"}`))
	case req.TokenSrc == bnusdAddress && len(req.Amount) < len(bnusdMinimum):
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"getQuote failed: Input amount too low","code":-23}`))
	default:
		_, _ = w.Write([]byte(`{"quotedAmount":"12345"}`))
	}
}

func (f *fakeSodax) currentKey(context.Context) (string, error) {
	key, _ := f.key.Load().(string)
	return key, nil
}

func (f *fakeSodax) track() func() {
	now := f.inFlight.Add(1)
	for {
		peak := f.maxInFlight.Load()
		if now <= peak || f.maxInFlight.CompareAndSwap(peak, now) {
			break
		}
	}
	return func() { f.inFlight.Add(-1) }
}

func newCatalogFixture(t *testing.T) (*Catalog, *fakeSodax, *pgxpool.Pool) {
	t.Helper()
	fake := &fakeSodax{amountsBySrc: map[string][]string{}}
	config := fixture(t, "sodax_config.json")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/be/config/all", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(config) })
	mux.HandleFunc("POST /v1/swaps/quote", fake.quote)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	pool := setupDB(t)
	catalog := &Catalog{
		Sodax:      SodaxSource{BaseURL: srv.URL, HTTP: srv.Client(), Key: fake.currentKey},
		DB:         pool,
		Limiter:    redisx.RateLimiter{Client: redistest.Start(t), Provider: "sodax", Limit: 1000, Window: time.Second},
		RetryDelay: time.Millisecond,
	}
	return catalog, fake, pool
}

func pairStatuses(t *testing.T, catalog *Catalog) map[string]string {
	t.Helper()
	pairs, err := listPairs(context.Background(), catalog.DB)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, p := range pairs {
		out[p.Base+"-"+p.Quote] = p.Status
	}
	return out
}

func TestCatalogBuildsHubPairsOnly(t *testing.T) {
	catalog, fake, _ := newCatalogFixture(t)
	if err := catalog.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	statuses := pairStatuses(t, catalog)
	if len(statuses) != 18 {
		t.Fatalf("want 4 tokens x 2 hubs x 2 directions + 2 hub pairs, got %d: %v", len(statuses), statuses)
	}
	for pair := range statuses {
		base, quote, _ := strings.Cut(pair, "-")
		if base != "USDC" && base != "HBAR" && quote != "USDC" && quote != "HBAR" {
			t.Errorf("non-hub pair %s", pair)
		}
	}
	for _, pair := range []string{"NVDA-AAPL", "AAPL-NVDA", "S-USDC", "bnUSDd-HBAR"} {
		if _, ok := statuses[pair]; ok {
			t.Errorf("forbidden pair %s", pair)
		}
	}
	if fake.maxInFlight.Load() > PROBE_CONCURRENCY {
		t.Errorf("concurrency %d > %d", fake.maxInFlight.Load(), PROBE_CONCURRENCY)
	}
}

func TestCatalogStatuses(t *testing.T) {
	catalog, fake, _ := newCatalogFixture(t)
	if err := catalog.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	statuses := pairStatuses(t, catalog)
	want := map[string]string{
		"ETH-USDC": "no_path", "HBAR-ETH": "no_path",
		"NVDA-USDC": "ok", "USDC-HBAR": "ok", "bnUSD-HBAR": "ok", "HBAR-USDC": "ok",
	}
	for pair, status := range want {
		if statuses[pair] != status {
			t.Errorf("%s = %q want %q", pair, statuses[pair], status)
		}
	}
	if fake.rateLimited.Load() != 1 {
		t.Fatal("429 never served")
	}
	if got := fake.amountsBySrc[usdcAddress][0]; got != "1000000" {
		t.Errorf("usdc probe amount %s", got)
	}
}

func TestCatalogRetriesMinimumWithTenfold(t *testing.T) {
	catalog, fake, _ := newCatalogFixture(t)
	if err := catalog.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	amounts := fake.amountsBySrc[bnusdAddress]
	slices.Sort(amounts)
	if !slices.Equal(amounts, []string{"12345", "12345", "123450", "123450"}) {
		t.Fatalf("bnUSD probe amounts %v", amounts)
	}
}

func TestCatalogPublishesStatusChanges(t *testing.T) {
	catalog, fake, pool := newCatalogFixture(t)
	ctx := context.Background()
	if err := catalog.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	fake.ethHasPath = true
	if err := catalog.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	var changed []string
	err := events.Drain(ctx, pool, "test", []string{events.SodaxPairStatusChange}, func(_ context.Context, e events.Event) error {
		var p pairStatusChange
		_ = json.Unmarshal(e.Payload, &p)
		changed = append(changed, p.Base+"-"+p.Quote+":"+p.From+">"+p.To)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 4 || !strings.HasSuffix(changed[0], ":no_path>ok") {
		t.Fatalf("changes %v", changed)
	}
}

func TestCatalogOutageKeepsPreviousStatuses(t *testing.T) {
	catalog, fake, pool := newCatalogFixture(t)
	ctx := context.Background()
	if err := catalog.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	before := pairStatuses(t, catalog)
	fake.outage.Store(true)
	if err := catalog.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if after := pairStatuses(t, catalog); !maps.Equal(before, after) {
		t.Fatalf("outage changed statuses:\n%v\n%v", before, after)
	}
	var published int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM shared.events`).Scan(&published)
	if published != 0 {
		t.Fatalf("outage published %d events", published)
	}
}

func TestCatalogReadsSodaxKeyPerCall(t *testing.T) {
	catalog, fake, _ := newCatalogFixture(t)
	ctx := context.Background()
	fake.key.Store("key-one")
	if err := catalog.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	fake.key.Store("key-two")
	if err := catalog.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"key-one", "key-two"} {
		if _, ok := fake.keysSeen.Load(key); !ok {
			t.Errorf("quote never sent with %s", key)
		}
	}
}
