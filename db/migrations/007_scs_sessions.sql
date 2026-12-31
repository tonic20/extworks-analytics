-- +goose Up
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '30s';

-- Existing HMAC digests cannot be reused by SCS. Only owner logins are reset.
-- squawk-ignore ban-drop-table
DROP TABLE owner_sessions;
CREATE TABLE owner_sessions (
    token text PRIMARY KEY,
    data bytea NOT NULL,
    expiry timestamptz NOT NULL
);
CREATE INDEX owner_sessions_expiry_idx ON owner_sessions (expiry);

-- +goose Down
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '30s';

DROP TABLE owner_sessions;
CREATE TABLE owner_sessions (
    digest bytea PRIMARY KEY,
    expires_at timestamptz NOT NULL
);
