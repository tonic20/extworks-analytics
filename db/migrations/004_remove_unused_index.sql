-- +goose NO TRANSACTION
-- +goose Up
SET lock_timeout = '2s';
SET statement_timeout = '30s';
-- Installation history uses activity and activations. Raw flows join by primary key.
DROP INDEX CONCURRENTLY IF EXISTS flows_installation;
RESET statement_timeout;
RESET lock_timeout;

-- +goose Down
SET lock_timeout = '2s';
SET statement_timeout = '30s';
CREATE INDEX CONCURRENTLY IF NOT EXISTS flows_installation ON flows (project, installation_id, created_at)
    WHERE installation_id IS NOT NULL;
RESET statement_timeout;
RESET lock_timeout;
