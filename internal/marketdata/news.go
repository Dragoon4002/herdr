package marketdata

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mmcdole/gofeed"
)

const (
	NEWS_INTERVAL      = 2 * time.Minute
	NEWS_LIMIT         = 100
	DEFAULT_NEWS_SINCE = 24 * time.Hour
	MIN_NAME_KEYWORD   = 4
	MAX_FEED_BYTES     = 5 << 20
	EDGAR_8K_FEED      = "https://www.sec.gov/cgi-bin/browse-edgar?action=getcurrent&type=8-K&count=100&output=atom"
)

var (
	defaultFeeds = []string{"https://cointelegraph.com/rss", "https://www.coindesk.com/arc/outboundfeeds/rss/", EDGAR_8K_FEED}
	cryptoNames  = map[string]string{"HEDERA": "HBAR", "BITCOIN": "BTC", "ETHEREUM": "ETH", "ETHER": "ETH"}
)

type NewsItem struct {
	ID      int64     `json:"id"`
	Source  string    `json:"source"`
	TS      time.Time `json:"ts"`
	Title   string    `json:"title"`
	URL     string    `json:"url"`
	Tickers []string  `json:"tickers"`
}

type News struct {
	Feeds     []string
	UserAgent string
	HTTP      *http.Client
	DB        *pgxpool.Pool
}

func (n *News) Sync(ctx context.Context, keywords map[string]string) error {
	var failed []string
	for _, feedURL := range n.Feeds {
		if err := n.syncFeed(ctx, feedURL, keywords); err != nil {
			failed = append(failed, err.Error())
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("news: %s", strings.Join(failed, "; "))
	}
	return nil
}

func (n *News) syncFeed(ctx context.Context, feedURL string, keywords map[string]string) error {
	feed, err := n.fetch(ctx, feedURL)
	if err != nil {
		return fmt.Errorf("%s: %w", feedURL, err)
	}
	source := feedSource(feedURL)
	batch := &pgx.Batch{}
	for _, item := range feed.Items {
		if item.Link == "" {
			slog.Warn("marketdata: news item without link skipped", "feed", source, "title", item.Title)
			continue
		}
		// Body is third-party text: stored for search, never treated as instructions downstream.
		batch.Queue(`INSERT INTO market.news (source, ts, title, url, tickers, body)
			VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (url) DO NOTHING`,
			source, itemTime(item), item.Title, item.Link, tickersIn(item.Title, keywords), item.Description)
	}
	return n.DB.SendBatch(ctx, batch).Close()
}

// SEC EDGAR rejects requests without a descriptive User-Agent.
func (n *News) fetch(ctx context.Context, feedURL string) (*gofeed.Feed, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("user-agent", n.UserAgent)
	resp, err := n.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	// A truncated feed fails to parse, which is the point: oversized feeds are rejected.
	return gofeed.NewParser().Parse(io.LimitReader(resp.Body, MAX_FEED_BYTES))
}

func feedSource(feedURL string) string {
	parsed, err := url.Parse(feedURL)
	if err != nil {
		return feedURL
	}
	return strings.TrimPrefix(parsed.Hostname(), "www.")
}

func itemTime(item *gofeed.Item) time.Time {
	for _, ts := range []*time.Time{item.PublishedParsed, item.UpdatedParsed} {
		if ts != nil {
			return ts.UTC()
		}
	}
	return time.Now().UTC()
}

func tickersIn(title string, keywords map[string]string) []string {
	tickers := []string{}
	for _, word := range strings.FieldsFunc(title, isWordBreak) {
		ticker, ok := keywords[strings.ToUpper(word)]
		if ok && !slices.Contains(tickers, ticker) {
			tickers = append(tickers, ticker)
		}
	}
	slices.Sort(tickers)
	return tickers
}

func isWordBreak(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }

// Keywords map an upper-cased title word to a ticker: symbols, plus the first word of SODAX stock names (NVIDIA -> NVDA).
func newsKeywords(ctx context.Context, pool *pgxpool.Pool, assets []string) (map[string]string, error) {
	keywords := map[string]string{}
	for name, ticker := range cryptoNames {
		keywords[name] = ticker
	}
	for _, asset := range assets {
		keywords[strings.ToUpper(asset)] = asset
	}
	tokens, err := listTokens(ctx, pool, "")
	if err != nil {
		return nil, err
	}
	for _, tok := range tokens {
		keywords[strings.ToUpper(tok.Symbol)] = tok.Symbol
		if first, _, _ := strings.Cut(tok.Name, " "); len(first) >= MIN_NAME_KEYWORD {
			keywords[strings.ToUpper(first)] = tok.Symbol
		}
	}
	return keywords, nil
}

func listNews(ctx context.Context, pool *pgxpool.Pool, asset string, since time.Time) ([]NewsItem, error) {
	rows, err := pool.Query(ctx, `SELECT id, source, ts, title, url, tickers FROM market.news
		WHERE ($1 = '' OR $1 = ANY (tickers)) AND ts >= $2 ORDER BY ts DESC, id DESC LIMIT $3`,
		asset, since, NEWS_LIMIT)
	if err != nil {
		return nil, fmt.Errorf("list news: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (NewsItem, error) {
		item, err := pgx.RowToStructByPos[NewsItem](row)
		item.TS = item.TS.UTC()
		return item, err
	})
}

type newsResponse struct {
	Items []NewsItem `json:"items"`
	freshness
}

func (a *API) news(w http.ResponseWriter, r *http.Request) {
	since, err := parseTimeOr(r.URL.Query().Get("since"), time.Now().UTC().Add(-DEFAULT_NEWS_SINCE))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_time", err.Error())
		return
	}
	items, err := listNews(r.Context(), a.DB, r.URL.Query().Get("asset"), since)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, newsResponse{items, freshness{Source: "news", TS: time.Now().UTC()}})
}
