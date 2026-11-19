CREATE TABLE certificate_hosts (
 project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 environment text NOT NULL, hostname text NOT NULL,
 first_seen timestamptz NOT NULL DEFAULT statement_timestamp(),
 last_seen timestamptz NOT NULL DEFAULT statement_timestamp(),
 sightings bigint NOT NULL DEFAULT 1,
 PRIMARY KEY(project_id,environment,hostname)
);
ALTER VIEW inventory_evidence RENAME TO inventory_httpx_evidence;
CREATE VIEW inventory_evidence AS
 SELECT * FROM inventory_httpx_evidence UNION ALL
 SELECT project_id,environment,hostname,ARRAY[]::text[],first_seen,last_seen,'crt.sh'::text FROM certificate_hosts;
CREATE VIEW passive_subdomains AS
 SELECT project_id,environment,hostname,last_seen,'Chaos'::text AS source FROM chaos_hosts
 UNION ALL SELECT project_id,environment,hostname,last_seen,'crt.sh'::text FROM certificate_hosts;
INSERT INTO schema_migrations VALUES(13);
