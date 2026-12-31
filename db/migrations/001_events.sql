-- +goose Up
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '20s';

-- A flow may first appear in a delayed batch without its start event.
CREATE TABLE flows (
    project text NOT NULL,
    flow_id uuid NOT NULL,
    channel text NOT NULL,
    browser text NOT NULL,
    version text,
    installation_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project, flow_id),
    CHECK (
        (channel = 'web' AND installation_id IS NULL AND version IS NULL)
        OR (channel = 'extension' AND installation_id IS NOT NULL AND version IS NOT NULL)
    )
);

CREATE INDEX flows_installation ON flows (project, installation_id, created_at)
    WHERE installation_id IS NOT NULL;

CREATE TABLE events (
    project text NOT NULL,
    event_id uuid NOT NULL,
    flow_id uuid NOT NULL,
    -- Sequence numbers restart for each attempt and match the int32 wire type.
    -- squawk-ignore prefer-bigint-over-int
    seq integer NOT NULL CHECK (seq > 0),
    occurred_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    name text NOT NULL,
    props jsonb NOT NULL CHECK (jsonb_typeof(props) = 'object'),
    PRIMARY KEY (project, event_id),
    UNIQUE (project, flow_id, seq),
    FOREIGN KEY (project, flow_id) REFERENCES flows (project, flow_id)
);

CREATE INDEX events_by_time ON events (project, occurred_at);

-- +goose Down
DROP TABLE events;
DROP TABLE flows;
