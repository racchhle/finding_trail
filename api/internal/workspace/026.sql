ALTER TABLE scan_jobs DROP CONSTRAINT IF EXISTS scan_jobs_profile_id_check;
ALTER TABLE scan_jobs ADD CONSTRAINT scan_jobs_profile_id_check CHECK(profile_id IN ('http-baseline-v1','web-safe-injection-v1','nuclei-sqli-v1','cors-misconfiguration-v1'));
ALTER TABLE scan_schedules DROP CONSTRAINT IF EXISTS scan_schedules_profile_id_check;
ALTER TABLE scan_schedules ADD CONSTRAINT scan_schedules_profile_id_check CHECK(profile_id IN ('http-baseline-v1','web-safe-injection-v1','nuclei-sqli-v1','cors-misconfiguration-v1'));
INSERT INTO schema_migrations VALUES(26);
