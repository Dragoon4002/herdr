-- +goose Up
CREATE TABLE agent.auth (
    id              boolean PRIMARY KEY DEFAULT true CHECK (id),
    passphrase_hash text NOT NULL CHECK (passphrase_hash LIKE '$argon2id$%'),
    created_at      timestamptz NOT NULL DEFAULT now()
);

-- A NULL daily_token_budget now means the default cap; lifting the cap is this explicit flag.
ALTER TABLE agent.llm_connections ADD COLUMN unlimited boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE agent.llm_connections DROP COLUMN unlimited;
DROP TABLE agent.auth;
