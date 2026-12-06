-- +goose Up
-- The kill switch lives on the mode row so order creation and pause serialise on one lock.
ALTER TABLE exec.mode ADD COLUMN paused boolean NOT NULL DEFAULT false;
UPDATE exec.mode SET paused = EXISTS (SELECT 1 FROM exec.limits WHERE key = '_state.paused' AND value = 'true');
DELETE FROM exec.limits WHERE key = '_state.paused';

-- +goose Down
INSERT INTO exec.limits (key, value) SELECT '_state.paused', paused::text FROM exec.mode
    ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value;
ALTER TABLE exec.mode DROP COLUMN paused;
