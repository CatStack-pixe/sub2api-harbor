-- Prevent cross-owner fallback routing and invalidate cached API-key snapshots
-- when a group's ownership changes.

CREATE OR REPLACE FUNCTION enforce_private_pool_fallback_ownership()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    fallback_owner BIGINT;
BEGIN
    IF NEW.fallback_group_id IS NOT NULL THEN
        SELECT owner_user_id INTO fallback_owner
        FROM groups
        WHERE id = NEW.fallback_group_id AND deleted_at IS NULL;
        IF NOT FOUND OR fallback_owner IS DISTINCT FROM NEW.owner_user_id THEN
            RAISE EXCEPTION 'group fallback must have the same owner';
        END IF;
    END IF;

    IF NEW.fallback_group_id_on_invalid_request IS NOT NULL THEN
        SELECT owner_user_id INTO fallback_owner
        FROM groups
        WHERE id = NEW.fallback_group_id_on_invalid_request AND deleted_at IS NULL;
        IF NOT FOUND OR fallback_owner IS DISTINCT FROM NEW.owner_user_id THEN
            RAISE EXCEPTION 'invalid-request fallback must have the same owner';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_groups_private_pool_fallback_owner ON groups;
CREATE TRIGGER trg_groups_private_pool_fallback_owner
BEFORE INSERT OR UPDATE OF owner_user_id, fallback_group_id, fallback_group_id_on_invalid_request ON groups
FOR EACH ROW EXECUTE FUNCTION enforce_private_pool_fallback_ownership();

CREATE OR REPLACE FUNCTION enqueue_group_auth_cache_invalidation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    target_group_id BIGINT;
BEGIN
    target_group_id := OLD.id;
    IF TG_OP = 'UPDATE'
       AND OLD.status IS NOT DISTINCT FROM NEW.status
       AND OLD.is_exclusive IS NOT DISTINCT FROM NEW.is_exclusive
       AND OLD.allow_image_generation IS NOT DISTINCT FROM NEW.allow_image_generation
       AND OLD.platform IS NOT DISTINCT FROM NEW.platform
       AND OLD.subscription_type IS NOT DISTINCT FROM NEW.subscription_type
       AND OLD.rate_multiplier IS NOT DISTINCT FROM NEW.rate_multiplier
       AND OLD.peak_rate_enabled IS NOT DISTINCT FROM NEW.peak_rate_enabled
       AND OLD.peak_start IS NOT DISTINCT FROM NEW.peak_start
       AND OLD.peak_end IS NOT DISTINCT FROM NEW.peak_end
       AND OLD.peak_rate_multiplier IS NOT DISTINCT FROM NEW.peak_rate_multiplier
       AND OLD.profit_control_enabled IS NOT DISTINCT FROM NEW.profit_control_enabled
       AND OLD.profit_min_margin IS NOT DISTINCT FROM NEW.profit_min_margin
       AND OLD.profit_safety_buffer IS NOT DISTINCT FROM NEW.profit_safety_buffer
       AND OLD.owner_user_id IS NOT DISTINCT FROM NEW.owner_user_id
       AND OLD.deleted_at IS NOT DISTINCT FROM NEW.deleted_at THEN
        RETURN NEW;
    END IF;

    INSERT INTO auth_cache_invalidation_outbox (cache_key)
    SELECT encode(sha256(convert_to(k.key, 'UTF8')), 'hex')
    FROM api_keys AS k
    WHERE k.group_id = target_group_id
      AND k.deleted_at IS NULL
      AND k.key <> '';
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;
