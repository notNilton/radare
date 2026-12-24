-- Migration 020: Immutable closing snapshots for shift, daily, and monthly closings.

CREATE TABLE IF NOT EXISTS closing_snapshots (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    workspace_id BIGINT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    workspace_version_id BIGINT NULL REFERENCES workspace_versions(id) ON DELETE SET NULL,
    workspace_version_num INT NOT NULL DEFAULT 0,
    closing_type TEXT NOT NULL CHECK (closing_type IN ('shift', 'daily', 'monthly')),
    window_start TIMESTAMPTZ NOT NULL,
    window_end TIMESTAMPTZ NOT NULL,
    raw_input JSONB NOT NULL DEFAULT '{}'::jsonb,
    reconciled_result JSONB NOT NULL DEFAULT '{}'::jsonb,
    global_test_summary JSONB NOT NULL DEFAULT '{}'::jsonb,
    nodal_test_summary JSONB NOT NULL DEFAULT '[]'::jsonb,
    approved_by BIGINT NULL REFERENCES users(id) ON DELETE SET NULL,
    approved_at TIMESTAMPTZ NULL,
    approval_comment TEXT NOT NULL DEFAULT '',
    locked BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE INDEX IF NOT EXISTS idx_closing_snapshots_tenant_workspace
    ON closing_snapshots (tenant_id, workspace_id, window_end DESC);

CREATE INDEX IF NOT EXISTS idx_closing_snapshots_type_window
    ON closing_snapshots (closing_type, window_start, window_end);

CREATE UNIQUE INDEX IF NOT EXISTS uq_closing_snapshots_workspace_type_window
    ON closing_snapshots (workspace_id, closing_type, window_start, window_end);

CREATE OR REPLACE FUNCTION prevent_locked_closing_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.locked = TRUE THEN
        RAISE EXCEPTION 'closing_snapshot % is locked and immutable', OLD.id;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_closing_snapshots_immutable ON closing_snapshots;
CREATE TRIGGER trg_closing_snapshots_immutable
    BEFORE UPDATE OR DELETE ON closing_snapshots
    FOR EACH ROW
    EXECUTE FUNCTION prevent_locked_closing_mutation();
