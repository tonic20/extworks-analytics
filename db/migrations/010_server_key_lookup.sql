-- +goose NO TRANSACTION
-- +goose Up
SET lock_timeout = '2s';
SET statement_timeout = '30s';

-- Each active server key must resolve to one project, just like a public key.
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS projects_server_hash ON projects (server_hash) WHERE server_hash IS NOT NULL;
RESET statement_timeout;
RESET lock_timeout;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS projects_server_hash;
