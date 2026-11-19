ALTER TABLE asset_observations ADD COLUMN service_details jsonb;
CREATE TABLE inventory_services (
 project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 environment text NOT NULL, hostname text NOT NULL, port integer NOT NULL CHECK(port BETWEEN 1 AND 65535),
 observed_at timestamptz NOT NULL, ips text[] NOT NULL, metadata jsonb NOT NULL,
 PRIMARY KEY(project_id,environment,hostname,port)
);
ALTER VIEW inventory_evidence RENAME TO inventory_host_evidence;
CREATE VIEW inventory_evidence AS
 SELECT * FROM inventory_host_evidence
 UNION ALL SELECT project_id,environment,hostname,ips,observed_at,observed_at,'Impor layanan'::text
 FROM inventory_services;
INSERT INTO schema_migrations VALUES(11);
