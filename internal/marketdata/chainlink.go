package marketdata

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/redisx"
)

const (
	LATEST_ROUND_DATA      = "0xfeaf968c"
	ROUND_ANSWER_WORD      = 1
	ROUND_UPDATED_WORD     = 3
	CHAINLINK_USD_DECIMALS = 8
	DIVERGENCE_INTERVAL    = time.Minute
	DIVERGENCE_COOLDOWN    = 15 * time.Minute
	DEFAULT_DIVERGENCE_PCT = 2
	PERCENT                = 100
	DIVERGENCE_REFERENCE   = VenueBinance
)

// Chainlink on Hedera has a 24h heartbeat: a sanity reference only, never a trading signal.
var chainlinkFeeds = map[string]string{
	"HBAR": "0xAF685FB45C12b92b5054ccb9313e135525F9b5d5",
	"BTC":  "0xaD01E27668658Cc8c1Ce6Ed31503D75F31eEf480",
	"ETH":  "0xd2D2CB0AEb29472C3008E291355757AD6225019e",
}

var errNoFeed = errors.New("chainlink: no feed for asset")

type Chainlink struct {
	RPCURL string
	HTTP   *http.Client
}

func (c Chainlink) Price(ctx context.Context, asset string) (float64, time.Time, error) {
	feed, ok := chainlinkFeeds[asset]
	if !ok {
		return 0, time.Time{}, errNoFeed
	}
	result, err := ethCall(ctx, c.HTTP, c.RPCURL, feed, LATEST_ROUND_DATA)
	if err != nil {
		return 0, time.Time{}, err
	}
	answer, errAnswer := abiWord(result, ROUND_ANSWER_WORD)
	updated, errUpdated := abiWord(result, ROUND_UPDATED_WORD)
	if err := errors.Join(errAnswer, errUpdated); err != nil {
		return 0, time.Time{}, err
	}
	px, _ := new(big.Rat).Mul(new(big.Rat).SetInt(answer), pow10(-CHAINLINK_USD_DECIMALS)).Float64()
	return px, time.Unix(updated.Int64(), 0).UTC(), nil
}

type DivergenceCheck struct {
	Chainlink    Chainlink
	DB           *pgxpool.Pool
	Redis        *redis.Client
	ThresholdPct float64
	Assets       []string
	mu           sync.Mutex
	lastAlert    map[string]time.Time
}

type divergence struct {
	Asset           string    `json:"asset"`
	Venue           string    `json:"venue"`
	Px              string    `json:"px"`
	OraclePx        float64   `json:"oracle_px"`
	DeviationPct    float64   `json:"deviation_pct"`
	OracleUpdatedAt time.Time `json:"oracle_updated_at"`
}

func (d *DivergenceCheck) Run(ctx context.Context) error {
	var errs []error
	for _, asset := range d.Assets {
		if err := d.checkAsset(ctx, asset); err != nil && !errors.Is(err, errNoFeed) && !errors.Is(err, redisx.ErrStale) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (d *DivergenceCheck) checkAsset(ctx context.Context, asset string) error {
	tick, err := redisx.LatestPrice(ctx, d.Redis, DIVERGENCE_REFERENCE, asset)
	if err != nil {
		return err
	}
	oracle, updated, err := d.Chainlink.Price(ctx, asset)
	if err != nil {
		return err
	}
	deviation, err := deviationPct(tick.Px, oracle)
	if err != nil {
		return fmt.Errorf("divergence %s: %w", asset, err)
	}
	if deviation <= d.ThresholdPct || d.inCooldown(asset) {
		return nil
	}
	if err := d.publish(ctx, divergence{asset, tick.Venue, tick.Px, oracle, deviation, updated}); err != nil {
		return err
	}
	d.markAlerted(asset)
	return nil
}

func deviationPct(livePx string, oracle float64) (float64, error) {
	live, err := strconv.ParseFloat(livePx, 64)
	if err != nil || oracle <= 0 {
		return 0, fmt.Errorf("bad prices %q %v", livePx, oracle)
	}
	return math.Abs(live-oracle) / oracle * PERCENT, nil
}

func (d *DivergenceCheck) inCooldown(asset string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return time.Since(d.lastAlert[asset]) < DIVERGENCE_COOLDOWN
}

func (d *DivergenceCheck) markAlerted(asset string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.lastAlert == nil {
		d.lastAlert = map[string]time.Time{}
	}
	d.lastAlert[asset] = time.Now()
}

func (d *DivergenceCheck) publish(ctx context.Context, payload divergence) error {
	return pgx.BeginFunc(ctx, d.DB, func(tx pgx.Tx) error {
		_, err := events.Publish(ctx, tx, events.Draft{Source: EVENT_SOURCE, Type: events.DataDivergence, Severity: events.Warn, Payload: payload})
		return err
	})
}
