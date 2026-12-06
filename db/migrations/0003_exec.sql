-- +goose Up
CREATE SCHEMA exec;

CREATE TYPE exec.trade_mode AS ENUM ('paper', 'live');

CREATE TABLE exec.wallet (
    account_id     text PRIMARY KEY,
    evm_address    text NOT NULL,
    key_ciphertext bytea NOT NULL,
    kdf_params     jsonb NOT NULL,
    created_via    text NOT NULL CHECK (created_via IN ('import', 'generated')),
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE exec.limits (
    key        text PRIMARY KEY,
    value      text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE exec.limit_changes (
    id         bigserial PRIMARY KEY,
    key        text NOT NULL,
    old        text,
    new        text NOT NULL,
    by         text NOT NULL,
    status     text NOT NULL CHECK (status IN ('pending', 'applied', 'rejected')),
    created_at timestamptz NOT NULL DEFAULT now(),
    hcs_tx     text
);

CREATE TABLE exec.mode (
    id         boolean PRIMARY KEY DEFAULT true CHECK (id),
    current    exec.trade_mode NOT NULL DEFAULT 'paper',
    changed_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO exec.mode DEFAULT VALUES;

CREATE TABLE exec.mode_changes (
    id         bigserial PRIMARY KEY,
    old        exec.trade_mode NOT NULL,
    new        exec.trade_mode NOT NULL,
    by         text NOT NULL,
    status     text NOT NULL CHECK (status IN ('pending', 'applied', 'rejected')),
    created_at timestamptz NOT NULL DEFAULT now(),
    hcs_tx     text
);

CREATE TABLE exec.approvals (
    id          bigserial PRIMARY KEY,
    action      jsonb NOT NULL,
    decision_id bigint,
    status      text NOT NULL CHECK (status IN ('pending', 'approved', 'rejected', 'expired')),
    expires_at  timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE exec.orders (
    id          bigserial PRIMARY KEY,
    venue       text NOT NULL,
    type        text NOT NULL,
    side        text NOT NULL CHECK (side IN ('buy', 'sell')),
    asset_in    text NOT NULL,
    asset_out   text NOT NULL,
    amount      numeric(38, 0) NOT NULL CHECK (amount > 0),
    decimals    smallint NOT NULL,
    price       numeric,
    status      text NOT NULL,
    venue_ref   text,
    mode        exec.trade_mode NOT NULL,
    decision_id bigint,
    source      text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE exec.fills (
    id       bigserial PRIMARY KEY,
    order_id bigint NOT NULL REFERENCES exec.orders (id),
    qty      numeric(38, 0) NOT NULL,
    price    numeric NOT NULL,
    fee      numeric(38, 0) NOT NULL DEFAULT 0,
    tx_id    text,
    ts       timestamptz NOT NULL DEFAULT now(),
    mode     exec.trade_mode NOT NULL
);

CREATE TABLE exec.positions (
    asset    text NOT NULL,
    mode     exec.trade_mode NOT NULL,
    qty      numeric(38, 0) NOT NULL,
    decimals smallint NOT NULL,
    avg_cost numeric NOT NULL,
    PRIMARY KEY (asset, mode)
);

CREATE TABLE exec.sodax_intents (
    id          bigserial PRIMARY KEY,
    order_id    bigint NOT NULL REFERENCES exec.orders (id),
    intent_hash text,
    src_tx_hash text,
    state       text NOT NULL,
    last_polled timestamptz
);

CREATE TABLE exec.hcs_records (
    seq          bigint NOT NULL,
    topic_id     text NOT NULL,
    decision_id  bigint,
    payload_hash text NOT NULL,
    tx_id        text NOT NULL,
    ts           timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (topic_id, seq)
);

-- +goose Down
DROP SCHEMA exec CASCADE;
