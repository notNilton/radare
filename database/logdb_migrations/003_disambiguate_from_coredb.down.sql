ALTER TABLE log_audit_events RENAME TO audit_logs;
ALTER TABLE log_reconciliation_runs RENAME TO reconciliation_runs;

UPDATE log_retention_config SET table_name = 'audit_logs' WHERE table_name = 'log_audit_events';
UPDATE log_retention_config SET table_name = 'reconciliation_runs' WHERE table_name = 'log_reconciliation_runs';
