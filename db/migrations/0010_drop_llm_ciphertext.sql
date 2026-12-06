-- +goose Up
-- Connection keys and headers live in shared.secrets (llm_conn:<id>) since 0007.
ALTER TABLE agent.llm_connections DROP COLUMN key_ciphertext, DROP COLUMN headers_ciphertext;

-- +goose Down
ALTER TABLE agent.llm_connections ADD COLUMN key_ciphertext bytea, ADD COLUMN headers_ciphertext bytea;
