CREATE TABLE asset_observations (
 project_id uuid NOT NULL,
 asset_id uuid NOT NULL,
 ip inet NOT NULL,
 origin text NOT NULL DEFAULT '',
 scan_id uuid,
 observed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(project_id,asset_id,ip,origin),
 FOREIGN KEY(project_id,asset_id) REFERENCES assets(project_id,id) ON DELETE CASCADE,
 FOREIGN KEY(project_id,scan_id) REFERENCES scan_jobs(project_id,id) ON DELETE CASCADE,
 CHECK ((origin = '') = (scan_id IS NULL))
);
CREATE INDEX asset_observations_ip ON asset_observations(project_id,ip);
INSERT INTO schema_migrations VALUES(6);
