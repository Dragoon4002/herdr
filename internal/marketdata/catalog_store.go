package marketdata

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/sodax"
)

const EVENT_SOURCE = "marketdata"

type pairStatusChange struct {
	Base  string `json:"base"`
	Quote string `json:"quote"`
	From  string `json:"from"`
	To    string `json:"to"`
	Error string `json:"error,omitempty"`
}

type PairRow struct {
	Base        string    `json:"base"`
	Quote       string    `json:"quote"`
	Status      string    `json:"status"`
	LastQuoteAt time.Time `json:"last_quote_at"`
	LastError   *string   `json:"last_error"`
}

type TokenRow struct {
	Symbol         string   `json:"symbol"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	TokenID        string   `json:"token_id"`
	EVMAddress     string   `json:"evm_address"`
	Decimals       uint8    `json:"decimals"`
	TradableQuotes []string `json:"tradable_quotes"`
}

func upsertTokens(ctx context.Context, pool *pgxpool.Pool, tokens []sodax.Token) error {
	batch := &pgx.Batch{}
	for _, tok := range tokens {
		batch.Queue(`INSERT INTO market.sodax_tokens (symbol, name, kind, token_id, evm_address, decimals)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (symbol) DO UPDATE SET name = $2, kind = $3, token_id = $4, evm_address = $5,
				decimals = $6, updated_at = now()`,
			tok.Symbol, tok.Name, tok.Kind(), tok.TokenID(), tok.Address, tok.Decimals)
	}
	if err := pool.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("upsert sodax tokens: %w", err)
	}
	return nil
}

func savePairResults(ctx context.Context, pool *pgxpool.Pool, results []probeResult) error {
	for _, r := range results {
		if r.Transient {
			slog.Warn("marketdata: sodax probe failed, keeping previous status", "base", r.Base, "quote", r.Quote, "err", r.Error)
			continue
		}
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return savePairResult(ctx, tx, r) })
		if err != nil {
			return fmt.Errorf("save pair %s-%s: %w", r.Base, r.Quote, err)
		}
	}
	return nil
}

// Status and its change event commit together so consumers never miss a transition.
func savePairResult(ctx context.Context, tx pgx.Tx, r probeResult) error {
	var previous string
	err := tx.QueryRow(ctx, `SELECT status FROM market.sodax_pairs WHERE base = $1 AND quote = $2 FOR UPDATE`,
		r.Base, r.Quote).Scan(&previous)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO market.sodax_pairs (base, quote, status, last_quote_at, last_error)
		VALUES ($1, $2, $3, now(), NULLIF($4, ''))
		ON CONFLICT (base, quote) DO UPDATE SET status = $3, last_quote_at = now(), last_error = NULLIF($4, '')`,
		r.Base, r.Quote, r.Status, r.Error)
	if err != nil || previous == "" || previous == r.Status {
		return err
	}
	_, err = events.Publish(ctx, tx, events.Draft{
		Source: EVENT_SOURCE, Type: events.SodaxPairStatusChange, Severity: changeSeverity(r.Status),
		Payload: pairStatusChange{r.Base, r.Quote, previous, r.Status, r.Error},
	})
	return err
}

func changeSeverity(status string) string {
	if status == StatusOK {
		return events.Info
	}
	return events.Warn
}

func listPairs(ctx context.Context, pool *pgxpool.Pool) ([]PairRow, error) {
	rows, err := pool.Query(ctx, `SELECT base, quote, status, last_quote_at, last_error
		FROM market.sodax_pairs ORDER BY base, quote`)
	if err != nil {
		return nil, fmt.Errorf("list pairs: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PairRow, error) {
		pair, err := pgx.RowToStructByPos[PairRow](row)
		pair.LastQuoteAt = pair.LastQuoteAt.UTC()
		return pair, err
	})
}

func listTokens(ctx context.Context, pool *pgxpool.Pool, kind string) ([]TokenRow, error) {
	rows, err := pool.Query(ctx, `SELECT t.symbol, t.name, t.kind, t.token_id, t.evm_address, t.decimals,
			COALESCE(array_agg(p.quote ORDER BY p.quote) FILTER (WHERE p.status = 'ok'), '{}')
		FROM market.sodax_tokens t LEFT JOIN market.sodax_pairs p ON p.base = t.symbol
		WHERE $1 = '' OR t.kind = $1
		GROUP BY t.symbol ORDER BY t.symbol`, kind)
	if err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TokenRow])
}

func findToken(ctx context.Context, pool *pgxpool.Pool, symbol string) (TokenRow, error) {
	var tok TokenRow
	err := pool.QueryRow(ctx, `SELECT symbol, evm_address, decimals FROM market.sodax_tokens WHERE symbol = $1`,
		symbol).Scan(&tok.Symbol, &tok.EVMAddress, &tok.Decimals)
	if errors.Is(err, pgx.ErrNoRows) {
		return tok, fmt.Errorf("%w: sodax has no hedera token %s", errUnsupportedPair, symbol)
	}
	return tok, err
}

func pairStatus(ctx context.Context, pool *pgxpool.Pool, base, quote string) (string, error) {
	var status string
	err := pool.QueryRow(ctx, `SELECT status FROM market.sodax_pairs WHERE base = $1 AND quote = $2`,
		base, quote).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return status, err
}
