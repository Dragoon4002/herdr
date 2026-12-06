-- +goose Up
CREATE SCHEMA shared;

CREATE TABLE shared.events (
    id         bigserial PRIMARY KEY,
    ts         timestamptz NOT NULL DEFAULT now(),
    source     text NOT NULL,
    type       text NOT NULL,
    severity   text NOT NULL DEFAULT 'info' CHECK (severity IN ('info', 'warn', 'critical')),
    payload    jsonb NOT NULL DEFAULT '{}',
    cause_id   bigint REFERENCES shared.events (id),
    depth      int NOT NULL DEFAULT 0 CHECK (depth >= 0),
    hcs_tx     text
);
CREATE INDEX events_type_id ON shared.events (type, id);

CREATE TABLE shared.consumer_cursors (
    consumer      text PRIMARY KEY,
    last_event_id bigint NOT NULL DEFAULT 0
);

-- +goose Down
DROP SCHEMA shared CASCADE;
