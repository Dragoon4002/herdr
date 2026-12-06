-- +goose Up
CREATE TABLE agent.auth (
    id              boolean PRIMARY KEY DEFAULT true CHECK (id),
    passphrase_hash text NOT NULL CHECK (passphrase_hash LIKE '$argon2id$%'),
    created_at      timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE agent.auth;
