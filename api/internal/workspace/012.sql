CREATE TABLE httpx_observations (
 project_id uuid NOT NULL, asset_id uuid NOT NULL, origin text NOT NULL,
 ip inet NOT NULL, observed_at timestamptz NOT NULL, service_details jsonb NOT NULL,
 PRIMARY KEY(project_id,asset_id,origin),
 FOREIGN KEY(project_id,asset_id) REFERENCES assets(project_id,id) ON DELETE CASCADE
);
ALTER VIEW inventory_evidence RENAME TO inventory_service_evidence;
CREATE VIEW inventory_evidence AS
 SELECT * FROM inventory_service_evidence UNION ALL
 SELECT a.project_id,a.environment,a.value,ARRAY[host(o.ip)],o.observed_at,o.observed_at,'httpx'::text
 FROM httpx_observations o JOIN assets a ON a.id=o.asset_id AND a.project_id=o.project_id;
INSERT INTO schema_migrations VALUES(12);
