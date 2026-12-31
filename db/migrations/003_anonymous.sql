-- +goose Up
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '20s';

CREATE TABLE anonymous_events (
    project text NOT NULL,
    event_id uuid NOT NULL,
    browser text NOT NULL,
    version text NOT NULL,
    occurred_at timestamptz NOT NULL,
    name text NOT NULL,
    props jsonb NOT NULL,
    PRIMARY KEY (project, event_id)
);
CREATE INDEX anonymous_by_time ON anonymous_events (project, occurred_at);

-- +goose Down
DROP TABLE anonymous_events;
