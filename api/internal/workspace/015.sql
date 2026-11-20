CREATE TABLE subfinder_hosts (
 project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 environment text NOT NULL, hostname text NOT NULL, provider text NOT NULL,
 first_seen timestamptz NOT NULL DEFAULT statement_timestamp(),
 last_seen timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY(project_id,environment,hostname,provider)
);
CREATE TABLE certspotter_hosts (
 hostname text PRIMARY KEY, first_seen timestamptz NOT NULL, last_seen timestamptz NOT NULL
);
CREATE VIEW discovered_host_evidence AS
 SELECT project_id,environment,hostname,first_seen,last_seen,'Subfinder / ' || provider AS source FROM subfinder_hosts
 UNION ALL
 SELECT DISTINCT a.project_id,a.environment,h.hostname,h.first_seen,h.last_seen,'Cert Spotter'::text
 FROM certspotter_hosts h JOIN assets a ON a.kind IN ('domain','subdomain')
 AND (h.hostname=a.value OR right(h.hostname,length(a.value)+1)='.' || a.value);
ALTER VIEW inventory_evidence RENAME TO inventory_certificate_evidence;
CREATE VIEW inventory_evidence AS
 SELECT * FROM inventory_certificate_evidence UNION ALL
 SELECT project_id,environment,hostname,ARRAY[]::text[],first_seen,last_seen,source FROM discovered_host_evidence;
ALTER VIEW passive_subdomains RENAME TO previous_passive_subdomains;
CREATE VIEW passive_subdomains AS
 SELECT * FROM previous_passive_subdomains UNION ALL
 SELECT project_id,environment,hostname,last_seen,source FROM discovered_host_evidence;
INSERT INTO schema_migrations VALUES(15);
