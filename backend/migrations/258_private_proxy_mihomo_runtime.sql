-- Store managed Mihomo outbound configuration separately from the user-facing
-- proxy columns. The column is selected only by the private proxy runtime.
ALTER TABLE proxies
    ADD COLUMN IF NOT EXISTS mihomo_config JSONB;

ALTER TABLE proxies
    ADD CONSTRAINT proxies_mihomo_config_protocol_check
    CHECK (
        mihomo_config IS NULL
        OR (
            jsonb_typeof(mihomo_config) = 'object'
            AND protocol IN ('vless', 'hysteria2')
            AND mihomo_config->>'type' = protocol
        )
    );

-- Mihomo exposes one loopback-only SOCKS listener per managed node. Keep the
-- deterministic ID-to-port mapping collision-free in the allocated range.
CREATE UNIQUE INDEX IF NOT EXISTS proxies_mihomo_runtime_port_unique
    ON proxies ((MOD(id, 40000)))
    WHERE mihomo_config IS NOT NULL AND deleted_at IS NULL;
