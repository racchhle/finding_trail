CREATE TABLE inventory_dns (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 environment text NOT NULL,
 hostname text NOT NULL,
 ips text[] NOT NULL,
 first_seen timestamptz NOT NULL DEFAULT clock_timestamp(),
 last_seen timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX inventory_dns_history ON inventory_dns(project_id,environment,hostname,id DESC);
CREATE VIEW latest_inventory_dns AS
 SELECT DISTINCT ON (project_id,environment,hostname) *
 FROM inventory_dns ORDER BY project_id,environment,hostname,id DESC;

ALTER TABLE asset_observations ADD COLUMN first_seen timestamptz;
UPDATE asset_observations SET first_seen=observed_at;
ALTER TABLE asset_observations ALTER COLUMN first_seen SET NOT NULL;
CREATE FUNCTION remember_first_observation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 NEW.first_seen := NEW.observed_at;
 RETURN NEW;
END $$;
CREATE TRIGGER first_observation BEFORE INSERT ON asset_observations
 FOR EACH ROW EXECUTE FUNCTION remember_first_observation();

CREATE VIEW inventory_evidence AS
 SELECT project_id,environment,hostname,ips,first_seen,last_seen,'Inventaris DNS'::text AS source
 FROM inventory_dns
 UNION ALL
 SELECT a.project_id,a.environment,a.value,ARRAY[host(o.ip)],o.first_seen,o.observed_at,
 CASE WHEN o.origin='' THEN 'Impor DNS' ELSE 'Scan HTTP' END
 FROM assets a JOIN asset_observations o ON a.id=o.asset_id AND a.project_id=o.project_id;
INSERT INTO schema_migrations VALUES(7);
