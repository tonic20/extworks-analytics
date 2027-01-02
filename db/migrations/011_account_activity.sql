-- +goose Up
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '30s';

ALTER TABLE projects ADD COLUMN report_hash bytea;

-- Membership is independent of event IDs, flows and browser installations.
CREATE TABLE account_activity (
    project text NOT NULL,
    day date NOT NULL,
    account_id uuid NOT NULL,
    source text NOT NULL CHECK (source IN ('web', 'mcp')),
    PRIMARY KEY (project, day, account_id, source)
);

CREATE TABLE daily_tool_calls (
    project text NOT NULL,
    day date NOT NULL,
    signed_in bigint NOT NULL,
    anonymous bigint NOT NULL,
    PRIMARY KEY (project, day)
);

-- +goose Down
DROP TABLE daily_tool_calls;
DROP TABLE account_activity;
ALTER TABLE projects DROP COLUMN report_hash;
