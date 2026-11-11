ALTER TABLE findings DROP CONSTRAINT findings_status_check;
ALTER TABLE findings ADD CONSTRAINT findings_status_check CHECK(status IN ('draft','confirmed','in_progress','ready_for_retest','closed','false_positive'));
ALTER TABLE findings ADD COLUMN workflow_version integer NOT NULL DEFAULT 0 CHECK(workflow_version>=0);
ALTER TABLE findings ADD COLUMN retest_criteria text NOT NULL DEFAULT '';
ALTER TABLE findings ADD COLUMN closed_at timestamptz;
CREATE TABLE finding_events (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 sequence bigint GENERATED ALWAYS AS IDENTITY,
 finding_id uuid NOT NULL REFERENCES findings ON DELETE CASCADE,
 kind text NOT NULL CHECK(kind IN ('assignment','criteria','remediation','retest_requested','retest_failed','retest_passed')),
 actor text NOT NULL,
 from_status text NOT NULL,
 to_status text NOT NULL,
 note text NOT NULL DEFAULT '',
 reference_text text NOT NULL DEFAULT '',
 criteria text NOT NULL DEFAULT '',
 assignee text NOT NULL DEFAULT '',
 previous_assignee text NOT NULL DEFAULT '',
 request_id uuid UNIQUE,
 remediation_id uuid,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(finding_id,id),
 FOREIGN KEY(finding_id,request_id) REFERENCES finding_events(finding_id,id),
 FOREIGN KEY(finding_id,remediation_id) REFERENCES finding_events(finding_id,id),
 CHECK((kind IN ('retest_failed','retest_passed'))=(request_id IS NOT NULL)),
 CHECK(kind<>'retest_requested' OR (remediation_id IS NOT NULL AND length(btrim(criteria))>0)),
 CHECK(kind NOT IN ('criteria','retest_failed','retest_passed') OR length(btrim(criteria))>0),
 CHECK(kind NOT IN ('remediation','retest_requested','retest_failed','retest_passed') OR length(btrim(note))>0),
 CHECK(kind<>'assignment' OR (assignee<>'' AND assignee<>previous_assignee)),
 CHECK(
  (kind IN ('assignment','criteria') AND from_status=to_status AND to_status IN ('confirmed','in_progress')) OR
  (kind='remediation' AND from_status IN ('confirmed','in_progress') AND to_status='in_progress') OR
  (kind='retest_requested' AND from_status='in_progress' AND to_status='ready_for_retest') OR
  (kind='retest_failed' AND from_status='ready_for_retest' AND to_status='in_progress') OR
  (kind='retest_passed' AND from_status='ready_for_retest' AND to_status='closed')
 )
);
CREATE INDEX finding_events_history ON finding_events(finding_id,sequence DESC);
ALTER TABLE findings ADD COLUMN active_retest_id uuid;
ALTER TABLE findings ADD FOREIGN KEY(id,active_retest_id) REFERENCES finding_events(finding_id,id);
ALTER TABLE findings ADD CHECK((status='ready_for_retest')=(active_retest_id IS NOT NULL));
ALTER TABLE findings ADD CHECK((status='closed')=(closed_at IS NOT NULL));
INSERT INTO schema_migrations VALUES(3);