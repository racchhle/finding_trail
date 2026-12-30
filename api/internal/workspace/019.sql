CREATE TABLE exposure_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 project_id uuid NOT NULL, asset_id uuid NOT NULL, origin text NOT NULL,
 source text NOT NULL, stream text NOT NULL, observed_at timestamptz NOT NULL,
 previous jsonb NOT NULL, current_state jsonb NOT NULL,
 FOREIGN KEY(project_id,asset_id) REFERENCES assets(project_id,id) ON DELETE CASCADE
);
CREATE INDEX exposure_events_timeline ON exposure_events(project_id,asset_id,observed_at DESC,id DESC);
CREATE INDEX exposure_events_stream ON exposure_events(project_id,asset_id,origin,source,stream,id DESC);

CREATE FUNCTION exposure_sample(address inet, details jsonb) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
 SELECT jsonb_build_object('ip',host(address)) || coalesce(jsonb_object_agg(key,value)
   FILTER (WHERE value NOT IN ('null','""') AND key IN
   ('status','title','issuer','expiresAt','certificateName','tlsVersion','cipherSuite','chainVerified')), '{}'::jsonb)
 FROM jsonb_each(coalesce(nullif(details,'null'), '{}'))
$$;

INSERT INTO exposure_events(project_id,asset_id,origin,source,stream,observed_at,previous,current_state)
 SELECT project_id,asset_id,origin,'httpx','',observed_at,'{}'::jsonb,exposure_sample(ip,service_details)
 FROM httpx_observations WHERE origin <> ''
 UNION ALL
 SELECT project_id,asset_id,origin,'Scan HTTP',host(ip),observed_at,'{}'::jsonb,exposure_sample(ip,service_details)
 FROM asset_observations WHERE origin <> '';

CREATE FUNCTION record_exposure_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 stream_key text := CASE WHEN TG_ARGV[0]='httpx' THEN '' ELSE host(NEW.ip) END;
 prior jsonb;
 sample jsonb;
BEGIN
 SELECT current_state INTO prior FROM exposure_events
 WHERE project_id=NEW.project_id AND asset_id=NEW.asset_id AND origin=NEW.origin
   AND source=TG_ARGV[0] AND stream=stream_key ORDER BY id DESC LIMIT 1;
 prior := coalesce(prior,'{}');
 sample := prior || exposure_sample(NEW.ip,NEW.service_details);
 IF sample <> prior THEN
   INSERT INTO exposure_events(project_id,asset_id,origin,source,stream,observed_at,previous,current_state)
   VALUES (NEW.project_id,NEW.asset_id,NEW.origin,TG_ARGV[0],stream_key,NEW.observed_at,prior,sample);
 END IF;
 RETURN NULL;
END $$;

CREATE TRIGGER log_httpx_exposure AFTER INSERT OR UPDATE ON httpx_observations
 FOR EACH ROW WHEN (NEW.origin <> '') EXECUTE FUNCTION record_exposure_change('httpx');
CREATE TRIGGER log_scan_exposure AFTER INSERT OR UPDATE ON asset_observations
 FOR EACH ROW WHEN (NEW.origin <> '') EXECUTE FUNCTION record_exposure_change('Scan HTTP');
INSERT INTO schema_migrations VALUES(19);
