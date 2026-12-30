ALTER TABLE assets
 ADD COLUMN triage_criticality text NOT NULL DEFAULT 'standard' CHECK(triage_criticality IN ('standard','critical')),
 ADD COLUMN triage_exposure text NOT NULL DEFAULT 'unknown' CHECK(triage_exposure IN ('unknown','internal','public')),
 ADD COLUMN triage_owner text,
 ADD COLUMN triage_version integer NOT NULL DEFAULT 0 CHECK(triage_version >= 0),
 ADD FOREIGN KEY(project_id,triage_owner) REFERENCES members(project_id,subject) ON DELETE SET NULL (triage_owner);

ALTER TABLE findings ADD COLUMN follow_up_due_at timestamptz;
CREATE INDEX findings_follow_up_due ON findings(project_id,follow_up_due_at,id)
 WHERE status IN ('confirmed','in_progress','ready_for_retest') AND follow_up_due_at IS NOT NULL;

CREATE FUNCTION finding_follow_up_hours(priority integer) RETURNS integer
LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT CASE priority WHEN 1 THEN 24 WHEN 2 THEN 72 WHEN 3 THEN 168 WHEN 4 THEN 720 ELSE 2160 END
$$;

CREATE OR REPLACE VIEW risk_findings AS
 SELECT f.project_id,a.environment,a.value AS asset,f.id,f.title,f.severity,f.source_confidence,f.status,f.source,
        ranking.score,
        CASE WHEN f.severity='info' THEN 5 WHEN ranking.score>=40 THEN 1 WHEN ranking.score>=30 THEN 2
             WHEN ranking.score>=20 THEN 3 WHEN ranking.score>=10 THEN 4 ELSE 5 END AS priority,
        a.triage_criticality AS criticality,a.triage_exposure AS exposure,signals.reviewed_evidence
 FROM findings f JOIN assets a ON a.project_id=f.project_id AND a.id=f.asset_id
 CROSS JOIN LATERAL (SELECT EXISTS(SELECT 1 FROM evidence e WHERE e.finding_id=f.id AND e.reviewed_by<>'') AS reviewed_evidence) signals
 CROSS JOIN LATERAL (SELECT
  CASE f.severity WHEN 'critical' THEN 40 WHEN 'high' THEN 30 WHEN 'medium' THEN 20 WHEN 'low' THEN 10 ELSE 0 END
  + CASE f.source_confidence WHEN 'confirmed' THEN 3 WHEN 'high' THEN 2 WHEN 'medium' THEN 1 ELSE 0 END
  + CASE WHEN lower(trim(a.environment)) IN ('prod','production','produksi') THEN 1 ELSE 0 END
  + CASE WHEN signals.reviewed_evidence THEN 2 ELSE 0 END
  + CASE WHEN a.triage_criticality='critical' THEN 5 ELSE 0 END
  + CASE WHEN a.triage_exposure='public' THEN 5 ELSE 0 END AS score) ranking
 WHERE f.status NOT IN ('closed','false_positive');

UPDATE findings f SET follow_up_due_at =
 coalesce((SELECT min(v.created_at) FROM validations v WHERE v.finding_id=f.id AND v.decision='confirmed'),f.created_at)
 + make_interval(hours => finding_follow_up_hours(r.priority))
 FROM risk_findings r WHERE r.id=f.id AND f.status IN ('confirmed','in_progress','ready_for_retest');

INSERT INTO schema_migrations VALUES(21);
