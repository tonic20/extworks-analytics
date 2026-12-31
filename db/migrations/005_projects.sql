-- +goose Up
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '30s';

-- Project IDs remain stable across key rotations. Existing event rows keep their IDs.
CREATE TABLE projects (
    id text PRIMARY KEY,
    settings jsonb NOT NULL,
    public_key text UNIQUE,
    server_hash bytea,
    revision bigint NOT NULL DEFAULT 1
);

ALTER TABLE flows ADD CONSTRAINT flows_channel_identity CHECK (
    (channel = 'web' AND version IS NULL)
    OR (channel = 'extension' AND installation_id IS NOT NULL AND version IS NOT NULL)
) NOT VALID;
-- The new check covers all old rows and allows web IDs. Swap both checks atomically.
-- squawk-ignore ban-drop-constraint
ALTER TABLE flows DROP CONSTRAINT flows_check;

-- +goose Down
-- Do not silently discard identities when reverting.
ALTER TABLE flows DROP CONSTRAINT flows_channel_identity;
ALTER TABLE flows ADD CONSTRAINT flows_check CHECK (
    (channel = 'web' AND installation_id IS NULL AND version IS NULL)
    OR (channel = 'extension' AND installation_id IS NOT NULL AND version IS NOT NULL)
);
DROP TABLE projects;
