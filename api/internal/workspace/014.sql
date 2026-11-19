ALTER TABLE scan_jobs ADD COLUMN inventory_note text NOT NULL DEFAULT '';
INSERT INTO schema_migrations VALUES(14);
