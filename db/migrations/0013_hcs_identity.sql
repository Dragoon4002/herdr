-- +goose Up
CREATE TABLE shared.hcs_identities (
    fund_name       text PRIMARY KEY,
    uaid            text NOT NULL,
    decisions_topic text NOT NULL,
    profile_topic   text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE shared.hcs_topics (
    name       text PRIMARY KEY,
    topic_id   text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE shared.hcs_topics;
DROP TABLE shared.hcs_identities;
