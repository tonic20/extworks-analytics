-- +goose Up
CREATE TABLE owner_sessions (
    digest bytea PRIMARY KEY,
    expires_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE owner_sessions;
