-- An inventory can be complete even when the file operation failed.
ALTER TABLE kobo_scans ADD COLUMN successful_at INTEGER;
-- Recognize a repeated result without applying its old inventory again.
ALTER TABLE kobo_results ADD COLUMN report_hash BLOB;
