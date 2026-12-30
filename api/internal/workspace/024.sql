CREATE TABLE scan_job_events (
 id bigserial PRIMARY KEY,
 project_id uuid NOT NULL,
 scan_id uuid NOT NULL,
 message text NOT NULL CHECK(length(message) BETWEEN 1 AND 500),
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(project_id,scan_id) REFERENCES scan_jobs(project_id,id) ON DELETE CASCADE
);
CREATE INDEX scan_job_events_scan ON scan_job_events(project_id,scan_id,created_at,id);
INSERT INTO schema_migrations VALUES(24);
