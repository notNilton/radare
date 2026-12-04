-- LogDB Migration 003: disambiguate table names from CoreDB.
--
-- audit_logs / reconciliation_runs share names with tables that also exist
-- in CoreDB (see coredb_migrations/007_create_audit_logs and
-- .../017_multi_tenant_v2_runtime, which already renamed CoreDB's own
-- reconciliation-run table to reconciliation_runs_core for this exact
-- reason). When LOG_DB_URL is left empty (LogDB aliased to CoreDB — see
-- database/logdb.go), migrating/seeding this schema against the aliased
-- connection collides with CoreDB's own tables of the same name: the
-- CREATE TABLE IF NOT EXISTS in migration 001 silently no-ops against
-- CoreDB's incompatible table, and the seed then fails inserting into it
-- (e.g. CoreDB's audit_logs.tenant_id is NOT NULL and this seed never sets
-- it). Renaming to log_-prefixed names makes this schema collision-proof
-- regardless of whether LogDB is aliased.

ALTER TABLE audit_logs RENAME TO log_audit_events;
ALTER TABLE reconciliation_runs RENAME TO log_reconciliation_runs;

UPDATE log_retention_config SET table_name = 'log_audit_events' WHERE table_name = 'audit_logs';
UPDATE log_retention_config SET table_name = 'log_reconciliation_runs' WHERE table_name = 'reconciliation_runs';

-- Defensive cleanup: migration 002 auto-discovers *every* table with a
-- created_at column in the target database. If this schema was ever applied
-- against an aliased CoreDB connection, that would have picked up CoreDB's
-- own operational tables (users, tags, reconciliations, ...) as "log"
-- tables subject to apply_log_retention() deletion. Remove anything that
-- isn't actually owned by this schema.
DELETE FROM log_retention_config
WHERE table_name NOT IN ('log_audit_events', 'log_reconciliation_runs', 'log_retention_config');
