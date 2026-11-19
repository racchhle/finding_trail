ALTER TABLE scan_results DROP CONSTRAINT scan_results_project_id_asset_id_fkey;
ALTER TABLE scan_results ADD CONSTRAINT scan_results_project_id_asset_id_fkey FOREIGN KEY(project_id,asset_id) REFERENCES assets(project_id,id) ON DELETE CASCADE;
INSERT INTO schema_migrations VALUES(5);
