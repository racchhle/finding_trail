CREATE TABLE assessments (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 name text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 scope jsonb NOT NULL, findings jsonb NOT NULL,
 UNIQUE(project_id,name)
);
CREATE INDEX assessments_project_time ON assessments(project_id,created_at DESC,id);
INSERT INTO schema_migrations VALUES(8);
