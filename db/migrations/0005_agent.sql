-- +goose Up
CREATE EXTENSION IF NOT EXISTS vector;
CREATE SCHEMA agent;

CREATE TABLE agent.sessions (
    id         bigserial PRIMARY KEY,
    channel    text NOT NULL CHECK (channel IN ('dashboard', 'telegram', 'cli', 'mcp')),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE agent.messages (
    id         bigserial PRIMARY KEY,
    session_id bigint NOT NULL REFERENCES agent.sessions (id) ON DELETE CASCADE,
    role       text NOT NULL,
    content    jsonb NOT NULL,
    ts         timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE agent.decisions (
    id          bigserial PRIMARY KEY,
    trigger     jsonb NOT NULL,
    source      text NOT NULL,
    asset       text NOT NULL,
    inputs_hash text NOT NULL,
    reports     jsonb,
    debate      jsonb,
    verdict     text,
    action      jsonb,
    risk_result jsonb,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX decisions_asset ON agent.decisions (asset, created_at DESC);

CREATE TABLE agent.outcomes (
    decision_id     bigint NOT NULL REFERENCES agent.decisions (id),
    horizon         interval NOT NULL,
    realized_return numeric,
    graded_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (decision_id, horizon)
);

CREATE TABLE agent.lessons (
    id          bigserial PRIMARY KEY,
    decision_id bigint REFERENCES agent.decisions (id),
    text        text NOT NULL,
    asset       text,
    regime      text,
    embedding   vector,
    tsv         tsvector GENERATED ALWAYS AS (to_tsvector('english', text)) STORED
);
CREATE INDEX lessons_tsv ON agent.lessons USING gin (tsv);

CREATE TABLE agent.user_profile (
    key   text PRIMARY KEY,
    value jsonb NOT NULL
);

CREATE TABLE agent.llm_connections (
    id                 bigserial PRIMARY KEY,
    name               text NOT NULL UNIQUE,
    type               text NOT NULL CHECK (type IN ('openai', 'anthropic')),
    base_url           text NOT NULL,
    key_ciphertext     bytea,
    headers_ciphertext bytea,
    extra_params       jsonb NOT NULL DEFAULT '{}',
    tls_mode           text NOT NULL DEFAULT 'verify' CHECK (tls_mode IN ('verify', 'custom_ca', 'skip')),
    ca_pem             text,
    timeout_s          int NOT NULL DEFAULT 120,
    max_concurrency    int NOT NULL DEFAULT 4 CHECK (max_concurrency > 0),
    daily_token_budget bigint CHECK (daily_token_budget > 0),
    last_test          jsonb
);

CREATE TABLE agent.llm_roles (
    role                   text PRIMARY KEY,
    connection_id          bigint NOT NULL REFERENCES agent.llm_connections (id),
    model                  text NOT NULL,
    fallback_connection_id bigint REFERENCES agent.llm_connections (id),
    fallback_model         text
);

CREATE TABLE agent.llm_usage (
    connection_id bigint NOT NULL REFERENCES agent.llm_connections (id) ON DELETE CASCADE,
    day           date NOT NULL,
    role          text NOT NULL,
    input_tokens  bigint NOT NULL DEFAULT 0,
    output_tokens bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (connection_id, day, role)
);

CREATE TABLE agent.api_tokens (
    id           bigserial PRIMARY KEY,
    name         text NOT NULL,
    client       text NOT NULL,
    scopes       text[] NOT NULL,
    hash         bytea NOT NULL UNIQUE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    revoked_at   timestamptz
);

CREATE TABLE agent.inbox (
    event_id bigint PRIMARY KEY REFERENCES shared.events (id),
    acked_at timestamptz
);

-- +goose Down
DROP SCHEMA agent CASCADE;
