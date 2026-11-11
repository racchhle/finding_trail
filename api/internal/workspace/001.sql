CREATE TABLE IF NOT EXISTS schema_migrations(version integer PRIMARY KEY);
CREATE TABLE projects (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), name text NOT NULL CHECK(length(name) BETWEEN 1 AND 120),
 description text NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE members (
 project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE, subject text NOT NULL,
 role text NOT NULL CHECK(role IN ('pentester','developer')), PRIMARY KEY(project_id,subject)
);
CREATE INDEX members_subject ON members(subject);
CREATE TABLE assets (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 kind text NOT NULL CHECK(kind IN ('ip','domain','subdomain','api')), value text NOT NULL, environment text NOT NULL,
 ports text NOT NULL DEFAULT '', path text NOT NULL DEFAULT '', UNIQUE(project_id,kind,value,environment), UNIQUE(project_id,id)
);
CREATE TABLE findings (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 asset_id uuid NOT NULL, title text NOT NULL, endpoint text NOT NULL DEFAULT '', description text NOT NULL DEFAULT '',
 impact text NOT NULL DEFAULT '', recommendation text NOT NULL DEFAULT '', assigned_to text,
 source text NOT NULL DEFAULT 'manual', source_severity text,
 catalog_id text NOT NULL DEFAULT '', catalog_severity text NOT NULL DEFAULT '', catalog_version text NOT NULL DEFAULT '',
 severity text NOT NULL CHECK(severity IN ('critical','high','medium','low','info')), rating_reason text NOT NULL DEFAULT '',
 status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','confirmed','false_positive')),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(project_id,asset_id) REFERENCES assets(project_id,id),
 FOREIGN KEY(project_id,assigned_to) REFERENCES members(project_id,subject)
);
CREATE INDEX findings_project ON findings(project_id,created_at DESC);
CREATE TABLE evidence (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), finding_id uuid NOT NULL REFERENCES findings ON DELETE CASCADE,
 kind text NOT NULL CHECK(kind IN ('request_response','sqlmap','note','screenshot')), title text NOT NULL,
 text text NOT NULL DEFAULT '', image bytea, mime text NOT NULL DEFAULT '', reviewed_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX evidence_finding ON evidence(finding_id);
CREATE TABLE validations (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), finding_id uuid NOT NULL REFERENCES findings ON DELETE CASCADE,
 decision text NOT NULL CHECK(decision IN ('confirmed','false_positive')), note text NOT NULL,
 actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO schema_migrations VALUES(1);