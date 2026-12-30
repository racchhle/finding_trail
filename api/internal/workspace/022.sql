ALTER TABLE scan_jobs ADD COLUMN zap_pages jsonb, ADD COLUMN zap_note text NOT NULL DEFAULT '';
CREATE INDEX scan_jobs_zap_pending ON scan_jobs(finished_at,id) WHERE zap_pages IS NOT NULL;
INSERT INTO schema_migrations VALUES(22);
