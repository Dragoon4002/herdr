-- +goose Up
CREATE SCHEMA market;

CREATE TABLE market.candles (
    asset text NOT NULL,
    venue text NOT NULL,
    tf    text NOT NULL,
    ts    timestamptz NOT NULL,
    o numeric NOT NULL, h numeric NOT NULL, l numeric NOT NULL, c numeric NOT NULL, v numeric NOT NULL,
    PRIMARY KEY (asset, venue, tf, ts)
);

CREATE TABLE market.funding (
    symbol text NOT NULL,
    venue  text NOT NULL,
    ts     timestamptz NOT NULL,
    rate   numeric NOT NULL,
    oi     numeric,
    mark   numeric,
    index  numeric,
    PRIMARY KEY (symbol, venue, ts)
);

CREATE TABLE market.news (
    id      bigserial PRIMARY KEY,
    source  text NOT NULL,
    ts      timestamptz NOT NULL,
    title   text NOT NULL,
    url     text NOT NULL UNIQUE,
    tickers text[] NOT NULL DEFAULT '{}',
    body    text NOT NULL DEFAULT '',
    tsv     tsvector GENERATED ALWAYS AS (to_tsvector('english', title || ' ' || body)) STORED
);
CREATE INDEX news_tsv ON market.news USING gin (tsv);
CREATE INDEX news_tickers ON market.news USING gin (tickers);

CREATE TABLE market.sodax_tokens (
    symbol      text PRIMARY KEY,
    name        text NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('stock', 'stable', 'native', 'crypto')),
    token_id    text NOT NULL,
    evm_address text NOT NULL,
    decimals    smallint NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE market.sodax_pairs (
    base          text NOT NULL REFERENCES market.sodax_tokens (symbol),
    quote         text NOT NULL REFERENCES market.sodax_tokens (symbol),
    status        text NOT NULL CHECK (status IN ('ok', 'no_path', 'error')),
    last_quote_at timestamptz NOT NULL DEFAULT now(),
    last_error    text,
    PRIMARY KEY (base, quote),
    CHECK (base <> quote)
);

-- +goose Down
DROP SCHEMA market CASCADE;
