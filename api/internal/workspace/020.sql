CREATE TABLE inventory_ownership_reviews (
 project_id uuid NOT NULL REFERENCES projects ON DELETE CASCADE,
 environment text NOT NULL, hostname text NOT NULL,
 version integer NOT NULL CHECK(version > 0),
 status text NOT NULL CHECK(status IN ('pending','confirmed','excluded')),
 note text NOT NULL CHECK(length(btrim(note)) BETWEEN 1 AND 1000),
 actor text NOT NULL, reviewer text NOT NULL,
 reviewed_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY(project_id,environment,hostname,version)
);

INSERT INTO schema_migrations VALUES(20);
