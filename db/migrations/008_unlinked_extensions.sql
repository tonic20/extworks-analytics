-- +goose Up
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '30s';

-- Keep version attribution for anonymous extension flows. Existing rows
-- already satisfy this weaker constraint, so no table scan is needed.
ALTER TABLE flows ADD CONSTRAINT flows_channel_version CHECK (
    (channel = 'web' AND version IS NULL)
    OR (channel = 'extension' AND version IS NOT NULL)
) NOT VALID;
-- squawk-ignore ban-drop-constraint
ALTER TABLE flows DROP CONSTRAINT flows_channel_identity;

-- +goose Down
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '30s';

-- Refuse rollback if it would require inventing installation identities.
ALTER TABLE flows ADD CONSTRAINT flows_channel_identity CHECK (
    (channel = 'web' AND version IS NULL)
    OR (channel = 'extension' AND installation_id IS NOT NULL AND version IS NOT NULL)
);
ALTER TABLE flows DROP CONSTRAINT flows_channel_version;
