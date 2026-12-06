-- +goose Up
-- The kill switch lives on the mode row so order creation and pause serialise on one lock.
ALTER TABLE exec.mode ADD COLUMN paused boolean NOT NULL DEFAULT false;
UPDATE exec.mode SET paused = EXISTS (SELECT 1 FROM exec.limits WHERE key = '_state.paused' AND value = 'true');
DELETE FROM exec.limits WHERE key = '_state.paused';

-- Unreconciled live orders keep counting toward caps; a decision may place at most one live order chain.
ALTER TABLE exec.orders ADD COLUMN reconciled_at timestamptz;
UPDATE exec.orders SET reconciled_at = created_at WHERE status = 'failed';
CREATE UNIQUE INDEX orders_decision_once ON exec.orders (decision_id)
    WHERE decision_id IS NOT NULL AND status NOT IN ('denied', 'moved');

-- Pending SODAX settles survive restarts: everything Settle needs lives on the intent row.
ALTER TABLE exec.sodax_intents
    ADD COLUMN intent        jsonb,
    ADD COLUMN relay_payload text,
    ADD COLUMN price_out     text,
    ADD COLUMN created_at    timestamptz NOT NULL DEFAULT now();

-- An approval executes only in the mode it was requested in.
ALTER TABLE exec.approvals ADD COLUMN mode exec.trade_mode;

-- +goose Down
ALTER TABLE exec.approvals DROP COLUMN mode;
ALTER TABLE exec.sodax_intents DROP COLUMN intent, DROP COLUMN relay_payload, DROP COLUMN price_out, DROP COLUMN created_at;
DROP INDEX exec.orders_decision_once;
ALTER TABLE exec.orders DROP COLUMN reconciled_at;
INSERT INTO exec.limits (key, value) SELECT '_state.paused', paused::text FROM exec.mode
    ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value;
ALTER TABLE exec.mode DROP COLUMN paused;
