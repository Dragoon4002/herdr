-- +goose Up
-- A failed order traded nothing, so its decision may be executed again.
DROP INDEX exec.orders_decision_once;
CREATE UNIQUE INDEX orders_decision_once ON exec.orders (decision_id)
    WHERE decision_id IS NOT NULL AND status NOT IN ('denied', 'moved', 'failed');

-- +goose Down
DROP INDEX exec.orders_decision_once;
CREATE UNIQUE INDEX orders_decision_once ON exec.orders (decision_id)
    WHERE decision_id IS NOT NULL AND status NOT IN ('denied', 'moved');
