package marketdata

import (
	"context"
	"net/http"
	"slices"
	"testing"
)

func TestTickersIn(t *testing.T) {
	keywords := map[string]string{"HBAR": "HBAR", "HEDERA": "HBAR", "BITCOIN": "BTC", "NVIDIA": "NVDA"}
	cases := map[string][]string{
		"Bitcoin slips as HBAR rallies on Hedera upgrade": {"BTC", "HBAR"},
		"8-K - NVIDIA CORP (0001045810) (Filer)":          {"NVDA"},
		"Hbarista opens a cafe":                           nil,
	}
	for title, want := range cases {
		if got := tickersIn(title, keywords); !slices.Equal(got, want) {
			t.Errorf("%q: %v want %v", title, got, want)
		}
	}
}

func TestNewsSyncAndEndpoint(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()
	srv := fixtureServer(t, map[string]string{"GET /rss": "news_rss.xml", "GET /edgar": "edgar_8k.xml"})
	news := &News{Feeds: []string{srv.URL + "/rss", srv.URL + "/edgar"}, UserAgent: "test", HTTP: srv.Client(), DB: pool}
	for range 2 {
		if err := news.Sync(ctx, map[string]string{"HBAR": "HBAR", "NVIDIA": "NVDA"}); err != nil {
			t.Fatal(err)
		}
	}
	mux := newMux(&API{DB: pool})

	var all newsResponse
	if code := getBody(t, mux, "/news?since=2026-01-01T00:00:00Z", &all); code != http.StatusOK || len(all.Items) != 4 {
		t.Fatalf("all %d %+v", code, all)
	}
	var nvda newsResponse
	getBody(t, mux, "/news?asset=NVDA&since=2026-01-01T00:00:00Z", &nvda)
	if len(nvda.Items) != 1 || nvda.Items[0].Source != "127.0.0.1" || nvda.Items[0].ID == 0 {
		t.Fatalf("nvda %+v", nvda)
	}
}
