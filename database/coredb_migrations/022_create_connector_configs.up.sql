-- Migration 022: Connector configurations for scheduled external historian polling.

CREATE TABLE IF NOT EXISTS connector_configs (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    connector_type TEXT NOT NULL,
    config_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    poll_interval_seconds INT NOT NULL DEFAULT 60 CHECK (poll_interval_seconds > 0),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    last_polled_at TIMESTAMPTZ NULL,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_connector_configs_tenant_enabled
    ON connector_configs (tenant_id, enabled);

CREATE UNIQUE INDEX IF NOT EXISTS uq_connector_configs_tenant_name
    ON connector_configs (tenant_id, name);
