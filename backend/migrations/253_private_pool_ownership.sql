ALTER TABLE users
    ADD COLUMN IF NOT EXISTS private_pool_enabled BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS owner_user_id BIGINT REFERENCES users(id) ON DELETE RESTRICT;
ALTER TABLE accounts
    ADD COLUMN IF NOT EXISTS owner_user_id BIGINT REFERENCES users(id) ON DELETE RESTRICT;
ALTER TABLE proxies
    ADD COLUMN IF NOT EXISTS owner_user_id BIGINT REFERENCES users(id) ON DELETE RESTRICT;
ALTER TABLE proxy_groups
    ADD COLUMN IF NOT EXISTS owner_user_id BIGINT REFERENCES users(id) ON DELETE RESTRICT;

DROP INDEX IF EXISTS groups_name_unique_active;
DROP INDEX IF EXISTS proxy_groups_name_unique_ci;

CREATE UNIQUE INDEX IF NOT EXISTS groups_platform_name_owner_unique_active
    ON groups (platform, LOWER(BTRIM(name)), COALESCE(owner_user_id, 0))
    WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS proxy_groups_name_owner_unique_ci
    ON proxy_groups (LOWER(BTRIM(name)), COALESCE(owner_user_id, 0));

CREATE INDEX IF NOT EXISTS groups_owner_status_idx ON groups(owner_user_id, status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS accounts_owner_platform_status_idx ON accounts(owner_user_id, platform, status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS proxies_owner_status_idx ON proxies(owner_user_id, status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS proxy_groups_owner_idx ON proxy_groups(owner_user_id);
