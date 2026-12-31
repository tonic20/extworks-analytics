-- +goose Up
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '20s';

CREATE TABLE activity (
    project text NOT NULL,
    installation_id uuid NOT NULL,
    day date NOT NULL,
    first_at timestamptz NOT NULL,
    browser text NOT NULL,
    version text NOT NULL,
    source text NOT NULL,
    PRIMARY KEY (project, day, installation_id, browser, version, source)
);

CREATE TABLE activations (
    project text NOT NULL,
    installation_id uuid NOT NULL,
    first_at timestamptz NOT NULL,
    browser text NOT NULL,
    version text NOT NULL,
    source text NOT NULL,
    PRIMARY KEY (project, installation_id)
);

-- +goose Down
DROP TABLE activations;
DROP TABLE activity;
