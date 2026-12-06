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

-- +goose Down
DROP INDEX exec.orders_decision_once;
ALTER TABLE exec.orders DROP COLUMN reconciled_at;
INSERT INTO exec.limits (key, value) SELECT '_state.paused', paused::text FROM exec.mode
    ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value;
ALTER TABLE exec.mode DROP COLUMN paused;
