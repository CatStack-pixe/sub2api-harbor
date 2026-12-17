-- Preserve uniqueness for platform-owned pools while allowing each user to
-- create private groups and proxy groups with names used by other owners.
DROP INDEX IF EXISTS groups_name_unique_active;
CREATE UNIQUE INDEX groups_name_unique_active
    ON groups(name)
    WHERE deleted_at IS NULL AND owner_user_id IS NULL;

DROP INDEX IF EXISTS proxy_groups_name_unique_ci;
CREATE UNIQUE INDEX proxy_groups_name_unique_ci
    ON proxy_groups ((LOWER(BTRIM(name))))
    WHERE owner_user_id IS NULL;
