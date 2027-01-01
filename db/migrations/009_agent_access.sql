-- +goose Up
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '30s';

CREATE TABLE agent_grants (
    id text PRIMARY KEY,
    owner_hash bytea NOT NULL,
    token_hash bytea,
    issuer text NOT NULL,
    subject text NOT NULL,
    client_id text NOT NULL,
    policy jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    last_used timestamptz,
    revoked_at timestamptz
);
CREATE UNIQUE INDEX agent_identity ON agent_grants (owner_hash, issuer, subject, client_id)
    WHERE issuer <> '' AND revoked_at IS NULL;

CREATE TABLE agent_changes (
    id text PRIMARY KEY,
    grant_id text NOT NULL REFERENCES agent_grants(id),
    state text NOT NULL,
    proposal jsonb NOT NULL,
    receipt jsonb,
    expires_at timestamptz NOT NULL
);
CREATE INDEX agent_changes_grant ON agent_changes (grant_id);
CREATE INDEX agent_changes_expiry ON agent_changes (expires_at);

CREATE TABLE agent_audit (
    request_id text NOT NULL,
    grant_id text NOT NULL,
    operation text NOT NULL,
    details jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX agent_audit_expiry ON agent_audit (created_at);

-- +goose Down
DROP TABLE agent_audit;
DROP TABLE agent_changes;
DROP TABLE agent_grants;
