CREATE TABLE finding_extra_assets (
 project_id uuid NOT NULL, finding_id uuid NOT NULL, asset_id uuid NOT NULL,
 PRIMARY KEY(finding_id,asset_id),
 FOREIGN KEY(project_id,finding_id) REFERENCES findings(project_id,id) ON DELETE CASCADE,
 FOREIGN KEY(project_id,asset_id) REFERENCES assets(project_id,id)
);
CREATE INDEX finding_extra_assets_by_asset ON finding_extra_assets(asset_id,finding_id);
CREATE VIEW finding_affected_assets AS
 SELECT id AS finding_id,asset_id FROM findings
 UNION ALL SELECT finding_id,asset_id FROM finding_extra_assets;
CREATE FUNCTION drop_promoted_extra_asset() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 DELETE FROM finding_extra_assets WHERE finding_id=NEW.id AND asset_id=NEW.asset_id;
 RETURN NEW;
END $$;
CREATE TRIGGER finding_primary_asset_changed AFTER UPDATE OF asset_id ON findings
 FOR EACH ROW WHEN (OLD.asset_id IS DISTINCT FROM NEW.asset_id) EXECUTE FUNCTION drop_promoted_extra_asset();

CREATE TABLE related_findings (
 project_id uuid NOT NULL, first_id uuid NOT NULL, second_id uuid NOT NULL,
 PRIMARY KEY(first_id,second_id), CHECK(first_id < second_id),
 FOREIGN KEY(project_id,first_id) REFERENCES findings(project_id,id) ON DELETE CASCADE,
 FOREIGN KEY(project_id,second_id) REFERENCES findings(project_id,id) ON DELETE CASCADE
);
CREATE INDEX related_findings_by_second ON related_findings(second_id,first_id);
INSERT INTO schema_migrations VALUES(9);
