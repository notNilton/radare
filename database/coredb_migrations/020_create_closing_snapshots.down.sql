DROP TRIGGER IF EXISTS trg_closing_snapshots_immutable ON closing_snapshots;
DROP FUNCTION IF EXISTS prevent_locked_closing_mutation();
DROP TABLE IF EXISTS closing_snapshots;
