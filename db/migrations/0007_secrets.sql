-- +goose Up
CREATE TABLE shared.secrets (
    name       text PRIMARY KEY,
    ciphertext bytea NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE shared.secrets;
