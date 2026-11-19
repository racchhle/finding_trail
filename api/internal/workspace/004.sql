CREATE TABLE scan_schedules (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 actor text NOT NULL, targets jsonb NOT NULL, profile_id text NOT NULL CHECK(profile_id='http-baseline-v1'),
 frequency text NOT NULL CHECK(frequency IN ('daily','weekly')), clock text NOT NULL CHECK(clock ~ '^[0-2][0-9]:[0-5][0-9]$'),
 weekday integer NOT NULL CHECK(weekday BETWEEN 0 AND 6), enabled boolean NOT NULL DEFAULT false,
 next_run_at timestamptz NOT NULL, reason text NOT NULL DEFAULT '', version integer NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(project_id,id)
);
CREATE INDEX scan_schedules_due ON scan_schedules(next_run_at) WHERE enabled;
CREATE TABLE scan_jobs (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 schedule_id uuid, actor text NOT NULL, targets jsonb NOT NULL, profile_id text NOT NULL CHECK(profile_id='http-baseline-v1'),
 trigger text NOT NULL CHECK(trigger IN ('manual','schedule')),
 status text NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','running','completed','failed','cancelled','incomplete')),
 cancel_requested boolean NOT NULL DEFAULT false, reason text NOT NULL DEFAULT '',
 requests integer NOT NULL DEFAULT 0 CHECK(requests>=0), result_count integer NOT NULL DEFAULT 0 CHECK(result_count>=0),
 scanner_version text NOT NULL DEFAULT 'nuclei-v3.11.1', template_version text NOT NULL DEFAULT 'http-baseline-v1',
 created_at timestamptz NOT NULL DEFAULT now(), started_at timestamptz, finished_at timestamptz,
 heartbeat_at timestamptz, UNIQUE(project_id,id),
 FOREIGN KEY(project_id,schedule_id) REFERENCES scan_schedules(project_id,id)
);
CREATE INDEX scan_jobs_queue ON scan_jobs(created_at,id) WHERE status='queued';
CREATE UNIQUE INDEX scan_schedule_active ON scan_jobs(schedule_id) WHERE status IN ('queued','running');
CREATE TABLE scan_results (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), project_id uuid NOT NULL, scan_id uuid NOT NULL, asset_id uuid NOT NULL,
 fingerprint text NOT NULL, finding_id uuid NOT NULL, title text NOT NULL, severity text NOT NULL, endpoint text NOT NULL,
 template_id text NOT NULL, created boolean NOT NULL, observed_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(scan_id,fingerprint),
 FOREIGN KEY(project_id,scan_id) REFERENCES scan_jobs(project_id,id) ON DELETE CASCADE,
 FOREIGN KEY(project_id,asset_id) REFERENCES assets(project_id,id),
 FOREIGN KEY(project_id,finding_id) REFERENCES findings(project_id,id) ON DELETE CASCADE
);
INSERT INTO schema_migrations VALUES(4);
