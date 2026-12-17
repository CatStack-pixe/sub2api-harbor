CREATE OR REPLACE FUNCTION enforce_private_pool_account_ownership()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    account_owner BIGINT;
    group_owner BIGINT;
BEGIN
    SELECT owner_user_id INTO account_owner
    FROM accounts WHERE id = NEW.account_id AND deleted_at IS NULL;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'account is unavailable';
    END IF;
    SELECT owner_user_id INTO group_owner
    FROM groups WHERE id = NEW.group_id AND deleted_at IS NULL;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'group is unavailable';
    END IF;
    IF account_owner IS DISTINCT FROM group_owner THEN
        RAISE EXCEPTION 'account and group ownership must match';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_account_groups_private_pool_owner ON account_groups;
CREATE TRIGGER trg_account_groups_private_pool_owner
BEFORE INSERT OR UPDATE ON account_groups
FOR EACH ROW EXECUTE FUNCTION enforce_private_pool_account_ownership();

CREATE OR REPLACE FUNCTION enforce_private_pool_proxy_ownership()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    proxy_owner BIGINT;
BEGIN
    IF NEW.proxy_id IS NULL THEN
        IF NEW.owner_user_id IS NOT NULL THEN
            RAISE EXCEPTION 'private accounts must use an owned proxy';
        END IF;
        RETURN NEW;
    END IF;

    SELECT owner_user_id INTO proxy_owner
    FROM proxies WHERE id = NEW.proxy_id AND deleted_at IS NULL;
    IF NOT FOUND OR NEW.owner_user_id IS DISTINCT FROM proxy_owner THEN
        RAISE EXCEPTION 'account and proxy ownership must match';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_accounts_private_pool_proxy_owner ON accounts;
CREATE TRIGGER trg_accounts_private_pool_proxy_owner
BEFORE INSERT OR UPDATE OF owner_user_id, proxy_id ON accounts
FOR EACH ROW EXECUTE FUNCTION enforce_private_pool_proxy_ownership();

CREATE OR REPLACE FUNCTION enforce_private_pool_proxy_group_ownership()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    group_owner BIGINT;
    backup_owner BIGINT;
BEGIN
    IF NEW.proxy_group_id IS NOT NULL THEN
        SELECT owner_user_id INTO group_owner
        FROM proxy_groups WHERE id = NEW.proxy_group_id;
        IF NOT FOUND OR NEW.owner_user_id IS DISTINCT FROM group_owner THEN
            RAISE EXCEPTION 'proxy and proxy group ownership must match';
        END IF;
    END IF;

    IF NEW.backup_proxy_id IS NOT NULL THEN
        SELECT owner_user_id INTO backup_owner
        FROM proxies WHERE id = NEW.backup_proxy_id AND deleted_at IS NULL;
        IF NOT FOUND OR NEW.owner_user_id IS DISTINCT FROM backup_owner THEN
            RAISE EXCEPTION 'proxy backup must have the same owner';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_proxies_private_pool_owner ON proxies;
CREATE TRIGGER trg_proxies_private_pool_owner
BEFORE INSERT OR UPDATE OF owner_user_id, proxy_group_id, backup_proxy_id ON proxies
FOR EACH ROW EXECUTE FUNCTION enforce_private_pool_proxy_group_ownership();

CREATE OR REPLACE FUNCTION enforce_private_pool_fallback_ownership()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    fallback_owner BIGINT;
BEGIN
    IF NEW.owner_user_id IS NULL THEN
        RETURN NEW;
    END IF;
    IF NEW.fallback_group_id IS NOT NULL THEN
        SELECT owner_user_id INTO fallback_owner FROM groups
        WHERE id=NEW.fallback_group_id AND deleted_at IS NULL;
        IF NOT FOUND OR fallback_owner IS DISTINCT FROM NEW.owner_user_id THEN
            RAISE EXCEPTION 'private group fallback must have the same owner';
        END IF;
    END IF;
    IF NEW.fallback_group_id_on_invalid_request IS NOT NULL THEN
        SELECT owner_user_id INTO fallback_owner FROM groups
        WHERE id=NEW.fallback_group_id_on_invalid_request AND deleted_at IS NULL;
        IF NOT FOUND OR fallback_owner IS DISTINCT FROM NEW.owner_user_id THEN
            RAISE EXCEPTION 'private group fallback must have the same owner';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_groups_private_pool_fallback_owner ON groups;
CREATE TRIGGER trg_groups_private_pool_fallback_owner
BEFORE INSERT OR UPDATE OF owner_user_id, fallback_group_id, fallback_group_id_on_invalid_request ON groups
FOR EACH ROW EXECUTE FUNCTION enforce_private_pool_fallback_ownership();
