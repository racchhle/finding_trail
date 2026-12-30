CREATE TABLE inventory_urls (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), project_id uuid NOT NULL, asset_id uuid NOT NULL,
 url text NOT NULL, sources text[] NOT NULL, status integer, title text NOT NULL DEFAULT '',
 first_seen timestamptz NOT NULL DEFAULT now(), last_seen timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(project_id,asset_id) REFERENCES assets(project_id,id) ON DELETE CASCADE,
 UNIQUE(asset_id,url)
);
CREATE TABLE inventory_url_evidence (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), url_id uuid NOT NULL REFERENCES inventory_urls ON DELETE CASCADE,
 note text NOT NULL, image bytea, reviewed_by text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON inventory_url_evidence(url_id,created_at);
INSERT INTO schema_migrations VALUES(17);
