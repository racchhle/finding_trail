CREATE TABLE inventory_port_reports (
 project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 environment text NOT NULL, hostname text NOT NULL, port integer NOT NULL CHECK(port BETWEEN 1 AND 65535),
 protocol text NOT NULL, source text NOT NULL, observed_at timestamptz NOT NULL,
 ips text[] NOT NULL, service text NOT NULL,
 PRIMARY KEY(project_id,environment,hostname,port,protocol,source)
);
ALTER VIEW inventory_evidence RENAME TO inventory_discovery_evidence;
CREATE VIEW inventory_evidence AS SELECT * FROM inventory_discovery_evidence UNION ALL
 SELECT project_id,environment,hostname,ips,observed_at,observed_at,source FROM inventory_port_reports;
INSERT INTO schema_migrations VALUES(16);
