ALTER TABLE findings ADD COLUMN source_confidence text CHECK(source_confidence IN ('false positive','low','medium','high','confirmed'));

CREATE VIEW risk_surface_services AS
 SELECT project_id,environment,hostname AS asset,port::text || '/tcp' AS port,
        coalesce(metadata->>'source','Impor layanan') AS source,metadata
 FROM inventory_services
 UNION ALL
 SELECT project_id,environment,hostname,port::text || '/' || protocol,source,'{}'::jsonb FROM inventory_port_reports
 UNION ALL
 SELECT a.project_id,a.environment,a.value,
        coalesce(substring(o.origin from ':([0-9]+)$'),CASE WHEN o.origin LIKE 'https://%' THEN '443' ELSE '80' END) || '/tcp',
        o.source,o.details
 FROM (
  SELECT project_id,asset_id,origin,'httpx' AS source,service_details AS details FROM httpx_observations
  UNION ALL SELECT project_id,asset_id,origin,'Scan HTTP',service_details FROM asset_observations
 ) o JOIN assets a ON a.project_id=o.project_id AND a.id=o.asset_id WHERE o.origin <> '';

CREATE VIEW risk_surface_items AS
 SELECT project_id,environment,'subdomains'::text AS metric,value AS item,value AS asset,'Scope'::text AS source
 FROM assets WHERE kind='subdomain'
 UNION ALL
 SELECT project_id,environment,'subdomains',hostname,hostname,source FROM passive_subdomains
 UNION ALL
 SELECT e.project_id,e.environment,'subdomains',e.hostname,e.hostname,e.source FROM inventory_evidence e
 WHERE EXISTS (SELECT 1 FROM assets a WHERE a.project_id=e.project_id AND a.environment=e.environment
 AND a.kind IN ('domain','subdomain') AND right(e.hostname,length(a.value)+1)='.' || a.value)
 UNION ALL
 SELECT project_id,environment,'ports',port,asset,source FROM risk_surface_services
 UNION ALL
 SELECT project_id,environment,'technologies',lower(trim(tech)),asset,source FROM risk_surface_services
 CROSS JOIN LATERAL jsonb_array_elements_text(metadata->'technologies') tech WHERE trim(tech) <> '';

CREATE VIEW risk_findings AS
 SELECT f.project_id,a.environment,a.value AS asset,f.id,f.title,f.severity,f.source_confidence,f.status,f.source,
 (CASE f.severity WHEN 'critical' THEN 40 WHEN 'high' THEN 30 WHEN 'medium' THEN 20 WHEN 'low' THEN 10 ELSE 0 END
 + CASE f.source_confidence WHEN 'confirmed' THEN 3 WHEN 'high' THEN 2 WHEN 'medium' THEN 1 ELSE 0 END
 + CASE WHEN lower(trim(a.environment)) IN ('prod','production','produksi') THEN 1 ELSE 0 END) AS score
 FROM findings f JOIN assets a ON a.project_id=f.project_id AND a.id=f.asset_id
 WHERE f.status NOT IN ('closed','false_positive');
INSERT INTO schema_migrations VALUES(18);
