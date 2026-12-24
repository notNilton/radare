-- Migration 021: Add workspace hierarchy columns (parent workspace, unit, area code).

ALTER TABLE workspaces
    ADD COLUMN IF NOT EXISTS parent_workspace_id BIGINT NULL REFERENCES workspaces(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS unit_id BIGINT NULL REFERENCES units(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS area_code VARCHAR(32) NULL;

CREATE INDEX IF NOT EXISTS idx_workspaces_parent_workspace_id
    ON workspaces (parent_workspace_id);

CREATE INDEX IF NOT EXISTS idx_workspaces_unit_id
    ON workspaces (unit_id);

CREATE INDEX IF NOT EXISTS idx_workspaces_area_code
    ON workspaces (area_code);
