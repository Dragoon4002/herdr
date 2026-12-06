-- +goose Up
CREATE SCHEMA strategy;

CREATE TABLE strategy.strategies (
    id         bigserial PRIMARY KEY,
    name       text NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('spec', 'python')),
    spec       jsonb,
    source     text,
    mode       text NOT NULL DEFAULT 'paper' CHECK (mode IN ('paper', 'live')),
    status     text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'stopped')),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'spec' AND spec IS NOT NULL) OR (kind = 'python' AND source IS NOT NULL))
);

CREATE TABLE strategy.monitors (
    id           bigserial PRIMARY KEY,
    condition    jsonb NOT NULL,
    action       jsonb NOT NULL,
    cooldown     interval NOT NULL DEFAULT '15 minutes',
    status       text NOT NULL DEFAULT 'armed' CHECK (status IN ('armed', 'fired', 'disabled')),
    last_fired   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE strategy.backtests (
    id         bigserial PRIMARY KEY,
    strategy   jsonb NOT NULL,
    range_from timestamptz NOT NULL,
    range_to   timestamptz NOT NULL,
    status     text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'done', 'failed')),
    report     jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE strategy.backtest_trades (
    backtest_id bigint NOT NULL REFERENCES strategy.backtests (id) ON DELETE CASCADE,
    ts          timestamptz NOT NULL,
    side        text NOT NULL,
    qty         numeric NOT NULL,
    price       numeric NOT NULL,
    pnl         numeric
);

CREATE TABLE strategy.schedules (
    id       bigserial PRIMARY KEY,
    cron     text NOT NULL,
    job      text NOT NULL UNIQUE,
    last_run timestamptz
);

-- +goose Down
DROP SCHEMA strategy CASCADE;
