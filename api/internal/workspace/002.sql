ALTER TABLE findings ADD COLUMN template_id text NOT NULL DEFAULT '';
ALTER TABLE findings ADD COLUMN source_endpoint text NOT NULL DEFAULT '';
ALTER TABLE findings ADD CONSTRAINT findings_project_id_id UNIQUE(project_id,id);
CREATE TABLE nuclei_results (
 project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 fingerprint text NOT NULL CHECK(fingerprint ~ '^[0-9a-f]{64}$'),
 finding_id uuid NOT NULL UNIQUE,
 file_hash text NOT NULL CHECK(file_hash ~ '^[0-9a-f]{64}$'),
 source_line integer NOT NULL CHECK(source_line>0),
 imported_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(project_id,fingerprint),
 FOREIGN KEY(project_id,finding_id) REFERENCES findings(project_id,id) ON DELETE CASCADE
);
INSERT INTO schema_migrations VALUES(2);