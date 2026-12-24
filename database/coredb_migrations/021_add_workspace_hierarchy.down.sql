DROP INDEX IF EXISTS idx_workspaces_area_code;
DROP INDEX IF EXISTS idx_workspaces_unit_id;
DROP INDEX IF EXISTS idx_workspaces_parent_workspace_id;

ALTER TABLE workspaces
    DROP COLUMN IF EXISTS area_code,
    DROP COLUMN IF EXISTS unit_id,
    DROP COLUMN IF EXISTS parent_workspace_id;
