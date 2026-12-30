package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func validateScanSnapshot(ctx context.Context, tx pgx.Tx, project, actor, profile string, targets []ScanTarget) error {
	var id, role string
	if err := tx.QueryRow(ctx, "SELECT id::text FROM projects WHERE id=$1 FOR UPDATE", project).Scan(&id); err != nil {
		return errors.New("Project scan tidak tersedia")
	}
	if err := tx.QueryRow(ctx, "SELECT role FROM members WHERE project_id=$1 AND subject=$2", project, actor).Scan(&role); err != nil || role != "pentester" {
		return errors.New("Pembuat scan tidak lagi memiliki peran pentester")
	}
	assets := []string{}
	seen := map[string]bool{}
	for _, target := range targets {
		if !seen[target.Asset.ID] {
			assets = append(assets, target.Asset.ID)
			seen[target.Asset.ID] = true
		}
	}
	parameters := []string(nil)
	if len(targets) > 0 {
		parameters = targets[0].Parameters
	}
	current, err := loadScanTargets(ctx, tx, project, scanInput{AssetIDs: assets, ProfileID: profile, Parameters: parameters})
	if err != nil {
		return errors.New("Scope scan tidak lagi tersedia")
	}
	before, _ := json.Marshal(targets)
	after, _ := json.Marshal(current)
	if string(before) != string(after) {
		return errors.New("Scope berubah; tinjau dan simpan ulang target scan")
	}
	return nil
}
func (s *Server) enqueueDueScans(ctx context.Context, now time.Time) error {
	rows, err := s.DB.Query(ctx, "SELECT id::text,project_id::text FROM scan_schedules WHERE enabled AND next_run_at<=$1 AND (NOT EXISTS(SELECT 1 FROM members WHERE project_id=scan_schedules.project_id AND subject=scan_schedules.actor AND role='pentester') OR ((SELECT count(*) FROM scan_jobs WHERE project_id=scan_schedules.project_id AND status IN ('queued','running'))<5 AND NOT EXISTS(SELECT 1 FROM scan_jobs WHERE schedule_id=scan_schedules.id AND status IN ('queued','running')))) ORDER BY next_run_at,id LIMIT 100", now)
	if err != nil {
		return err
	}
	type due struct{ id, project string }
	items := []due{}
	for rows.Next() {
		var item due
		if err = rows.Scan(&item.id, &item.project); err != nil {
			rows.Close()
			return err
		}
		items = append(items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, item := range items {
		if err = s.enqueueSchedule(ctx, now, item.id, item.project); err != nil {
			return err
		}
	}
	return nil
}
func (s *Server) enqueueSchedule(ctx context.Context, now time.Time, id, project string) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Same lock order as API mutations: project, then schedule/job.
	var exists string
	if err = tx.QueryRow(ctx, "SELECT id::text FROM projects WHERE id=$1 FOR UPDATE", project).Scan(&exists); isMissing(err) {
		return nil
	} else if err != nil {
		return err
	}
	var actor, frequency, clock string
	var weekday int
	var raw []byte
	err = tx.QueryRow(ctx, "SELECT actor,targets,frequency,clock,weekday FROM scan_schedules WHERE id=$1 AND enabled AND next_run_at<=$2 FOR UPDATE", id, now).Scan(&actor, &raw, &frequency, &clock, &weekday)
	if isMissing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var targets []ScanTarget
	if err = json.Unmarshal(raw, &targets); err != nil {
		return err
	}
	if policyErr := validateScanSnapshot(ctx, tx, project, actor, scanProfile, targets); policyErr != nil {
		_, err = tx.Exec(ctx, "UPDATE scan_schedules SET enabled=false,reason=$2,version=version+1 WHERE id=$1", id, policyErr.Error())
	} else {
		room, e := scanQueueRoom(ctx, tx, project)
		if e != nil {
			return e
		}
		var active bool
		if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM scan_jobs WHERE schedule_id=$1 AND status IN ('queued','running'))", id).Scan(&active); e != nil {
			return e
		}
		if !room || active {
			return tx.Commit(ctx)
		} // Keep the original due time: enqueue one catch-up when capacity returns.
		if _, err = insertScan(ctx, tx, project, actor, "schedule", &id, targets); err != nil {
			return err
		}
		next, e := nextScanTime(now, frequency, clock, weekday)
		if e != nil {
			return e
		}
		_, err = tx.Exec(ctx, "UPDATE scan_schedules SET next_run_at=$2,reason='',version=version+1 WHERE id=$1", id, next)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type scanWork struct {
	ID, Project, Actor, Profile string
	Targets                     []ScanTarget
}

func (s *Server) claimScan(ctx context.Context, ownerPID uint32) (*scanWork, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	work := &scanWork{}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT id::text,project_id::text,actor,profile_id,targets FROM scan_jobs WHERE status='queued' AND NOT cancel_requested ORDER BY created_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&work.ID, &work.Project, &work.Actor, &work.Profile, &raw)
	if isMissing(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &work.Targets); err != nil {
		return nil, err
	}
	// Release the job row lock before project locking, preserving API lock order.
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	tx, err = s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	policyErr := validateScanSnapshot(ctx, tx, work.Project, work.Actor, work.Profile, work.Targets)
	status, reason := "running", ""
	if policyErr != nil {
		status = "failed"
		reason = policyErr.Error()
	}
	tag, err := tx.Exec(ctx, `UPDATE scan_jobs SET status=$2,reason=$3,started_at=now(),heartbeat_at=now(),finished_at=CASE WHEN $2='failed' THEN now() ELSE NULL END WHERE id=$1 AND status='queued' AND NOT cancel_requested AND EXISTS(SELECT 1 FROM pg_locks WHERE locktype='advisory' AND classid=0 AND objid=475130 AND objsubid=1 AND mode='ExclusiveLock' AND granted AND pid=$4)`, work.ID, status, reason, ownerPID)
	if err == nil && status == "running" && tag.RowsAffected() > 0 {
		_, err = tx.Exec(ctx, "INSERT INTO scan_job_events(project_id,scan_id,message) VALUES($1,$2,'Worker memulai scan')", work.Project, work.ID)
	}
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	if status == "failed" || tag.RowsAffected() == 0 {
		return nil, nil
	}
	return work, nil
}
func (s *Server) persistScanResult(ctx context.Context, work *scanWork, row NucleiRow, target ScanTarget) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return errors.New("Penyimpanan hasil scan gagal")
	}
	defer tx.Rollback(ctx)
	if err = validateScanSnapshot(ctx, tx, work.Project, work.Actor, work.Profile, work.Targets); err != nil {
		return err
	}
	var active bool
	err = tx.QueryRow(ctx, "SELECT status='running' AND NOT cancel_requested FROM scan_jobs WHERE id=$1 FOR UPDATE", work.ID).Scan(&active)
	if err != nil || !active {
		return errors.New("Pekerjaan scan tidak lagi aktif")
	}
	var finding string
	created := false
	err = tx.QueryRow(ctx, "SELECT finding_id::text FROM nuclei_results WHERE project_id=$1 AND fingerprint=$2", work.Project, row.Fingerprint).Scan(&finding)
	if isMissing(err) {
		err = tx.QueryRow(ctx, `INSERT INTO findings(project_id,asset_id,title,endpoint,description,recommendation,source,source_severity,severity,template_id,source_endpoint) VALUES($1,$2,$3,$4,$5,$6,'nuclei',$7,$8,$9,$4) RETURNING id::text`, work.Project, target.Asset.ID, row.Title, row.Endpoint, row.Description, row.Recommendation, row.SourceSeverity, row.Severity, row.TemplateID).Scan(&finding)
		if err == nil {
			_, err = tx.Exec(ctx, "INSERT INTO nuclei_results(project_id,fingerprint,finding_id,file_hash,source_line,imported_by) VALUES($1,$2,$3,$2,1,$4)", work.Project, row.Fingerprint, finding, work.Actor)
		}
		created = true
	}
	if err != nil {
		return errors.New("Penyimpanan temuan scan gagal")
	}
	tag, err := tx.Exec(ctx, `INSERT INTO scan_results(project_id,scan_id,asset_id,fingerprint,finding_id,title,severity,endpoint,template_id,created) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT(scan_id,fingerprint) DO NOTHING`, work.Project, work.ID, target.Asset.ID, row.Fingerprint, finding, row.Title, row.Severity, row.Endpoint, row.TemplateID, created)
	if err == nil && tag.RowsAffected() > 0 {
		_, err = tx.Exec(ctx, "UPDATE scan_jobs SET result_count=result_count+1 WHERE id=$1", work.ID)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		return errors.New("Penyimpanan hasil scan gagal")
	}
	return nil
}
func (s *Server) executeScan(ctx context.Context, lock *pgxpool.Conn, work *scanWork, cfg ScanConfig) {
	runCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	state := &scanRunState{pages: &sync.Map{}}
	state.progress = func(message string) { s.recordScanEvent(runCtx, work.ID, message) }
	state.authorize = func(check context.Context) error {
		bounded, cancelCheck := context.WithTimeout(check, 2*time.Second)
		defer cancelCheck()
		tx, err := s.DB.Begin(bounded)
		if err != nil {
			return errors.New("Otorisasi scan tidak dapat diperiksa")
		}
		defer tx.Rollback(bounded)
		if err = validateScanSnapshot(bounded, tx, work.Project, work.Actor, work.Profile, work.Targets); err != nil {
			return err
		}
		var active bool
		if err = tx.QueryRow(bounded, "SELECT status='running' AND NOT cancel_requested FROM scan_jobs WHERE id=$1 AND EXISTS(SELECT 1 FROM pg_locks WHERE locktype='advisory' AND classid=0 AND objid=475130 AND objsubid=1 AND mode='ExclusiveLock' AND granted AND pid=$2)", work.ID, lock.Conn().PgConn().PID()).Scan(&active); err != nil || !active {
			return errors.New("Pekerjaan scan tidak lagi aktif")
		}
		return nil
	}
	done := make(chan struct{})
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-runCtx.Done():
				return
			case <-ticker.C:
			}
			check, cancelCheck := context.WithTimeout(runCtx, 3*time.Second)
			var active bool
			err := lock.QueryRow(check, `UPDATE scan_jobs j SET heartbeat_at=now(),requests=$2 WHERE j.id=$1 RETURNING j.status='running' AND NOT j.cancel_requested AND EXISTS(SELECT 1 FROM members WHERE project_id=j.project_id AND subject=j.actor AND role='pentester')`, work.ID, state.requests.Load()).Scan(&active)
			cancelCheck()
			if err != nil || !active {
				cancel()
				return
			}
		}
	}()
	log.Printf("Scan started id=%s targets=%d profile=%s", work.ID, len(work.Targets), work.Profile)
	var err error
	switch work.Profile {
	case corsMisconfigurationScanProfile:
		state.report("Memulai pemeriksaan CORS misconfiguration tanpa autentikasi")
		err = runCORS(runCtx, work.Targets, cfg, state, func(row NucleiRow, target ScanTarget) error { return s.persistScanResult(runCtx, work, row, target) })
	case safeInjectionScanProfile:
		cfg.Rate = min(cfg.Rate, 2)
		state.report("Memulai pemeriksaan reflected XSS, eksekusi JavaScript, dan SQL injection boolean")
		err = runSafeInjection(runCtx, work.Targets, cfg, state, func(row NucleiRow, target ScanTarget) error { return s.persistScanResult(runCtx, work, row, target) })
	case nucleiSQLiScanProfile:
		state.report("Memulai Nuclei SQLi: template publik, DAST, dan OAST")
		err = runNucleiSQLi(runCtx, work.Targets, cfg, state, func(row NucleiRow, target ScanTarget) error { return s.persistScanResult(runCtx, work, row, target) })
	default:
		state.report("Memulai pemeriksaan baseline HTTP")
		err = runNuclei(runCtx, work.Targets, cfg, state, func(row NucleiRow, target ScanTarget) error { return s.persistScanResult(runCtx, work, row, target) })
	}
	state.report("Pemeriksaan utama selesai")
	inventoryNote := ""
	if state.requestSlots.Load() < scanRequestLimit && runCtx.Err() == nil && state.authorize(runCtx) == nil {
		inventoryNote = s.enrichScanInventory(runCtx, work, state)
	}
	close(done)
	<-monitorDone
	finish, cancelFinish := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelFinish()
	status, reason := "completed", ""
	if err != nil {
		status = "incomplete"
		reason = err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			reason = "Batas waktu scan tercapai"
		}
		if errors.Is(err, context.Canceled) {
			reason = "Scan terputus atau izin pelaksana berubah"
		}
	}
	if ctx.Err() != nil {
		status = "incomplete"
		reason = "Worker berhenti sebelum scan selesai"
	}
	type observation struct {
		observedService
		Seen    time.Time `json:"observed_at"`
		Details any       `json:"details,omitempty"`
		HTTPX   bool      `json:"httpx"`
	}
	observations := []observation{}
	state.observed.Range(func(key, value any) bool {
		details, _ := state.baseResponses.Load(key)
		page, _ := state.pages.Load(key)
		cached, _ := page.(scanPage)
		checked := cached.checked
		observations = append(observations, observation{key.(observedService), value.(time.Time), details, checked})
		return true
	})
	pages := []zapPage{}
	state.zapPages.Range(func(_, value any) bool {
		pages = append(pages, value.(zapPage))
		return true
	})
	_, updateErr := s.DB.Exec(finish, `WITH finished AS (
		UPDATE scan_jobs SET status=CASE WHEN cancel_requested THEN 'cancelled' ELSE $2 END,
			reason=CASE WHEN cancel_requested THEN 'Dibatalkan oleh pentester' ELSE $3 END,
			requests=$4,inventory_note=$6,
		zap_pages=CASE WHEN NOT cancel_requested AND $2='completed' AND jsonb_array_length($7::jsonb)>0 THEN $7::jsonb ELSE NULL END,heartbeat_at=now(),finished_at=now()
		WHERE id=$1 AND status='running'
		RETURNING id,project_id,status
	), samples AS (
		SELECT f.project_id,f.id,o.* FROM finished f
		CROSS JOIN jsonb_to_recordset($5::jsonb) AS o(asset_id uuid,ip inet,origin text,observed_at timestamptz,details jsonb,httpx boolean)
		JOIN assets a ON a.id=o.asset_id WHERE f.status IN ('completed','incomplete') AND a.project_id=f.project_id
	), stored_httpx AS (
		INSERT INTO httpx_observations(project_id,asset_id,origin,ip,observed_at,service_details)
		SELECT DISTINCT ON(project_id,asset_id,origin) project_id,asset_id,origin,ip,observed_at,details FROM samples WHERE httpx
		ORDER BY project_id,asset_id,origin,observed_at DESC,ip
		ON CONFLICT(project_id,asset_id,origin) DO UPDATE SET ip=EXCLUDED.ip,observed_at=EXCLUDED.observed_at,
		service_details=EXCLUDED.service_details WHERE httpx_observations.observed_at<=EXCLUDED.observed_at
	)
	INSERT INTO asset_observations(project_id,asset_id,ip,origin,scan_id,observed_at,service_details)
	SELECT project_id,asset_id,ip,origin,id,observed_at,details FROM samples
	ON CONFLICT(project_id,asset_id,ip,origin) DO UPDATE
		SET scan_id=EXCLUDED.scan_id,observed_at=EXCLUDED.observed_at,service_details=EXCLUDED.service_details
		WHERE asset_observations.observed_at <= EXCLUDED.observed_at`, work.ID, status, reason, state.requests.Load(), observations, inventoryNote, pages)
	if updateErr != nil {
		log.Print("Scan final status persistence failed")
	} else {
		s.recordScanEvent(finish, work.ID, "Proses scan berakhir; status akhir tersedia pada ringkasan")
	}
	log.Printf("Scan finished id=%s status=%s requests=%d", work.ID, status, state.requests.Load())
}

// A dedicated database session lock serializes dispatch across worker replicas.
func (s *Server) RunScanWorker(ctx context.Context, cfg ScanConfig) error {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		if err := s.scanWorkerCycle(ctx, cfg); err != nil && ctx.Err() == nil {
			log.Print("Scan worker cycle failed; retrying")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
func (s *Server) scanWorkerCycle(ctx context.Context, cfg ScanConfig) error {
	lock, err := s.DB.Acquire(ctx)
	if err != nil {
		return err
	}
	defer lock.Release()
	var acquired bool
	if err = lock.QueryRow(ctx, "SELECT pg_try_advisory_lock(475130)").Scan(&acquired); err != nil || !acquired {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if _, e := lock.Exec(cleanup, "SELECT pg_advisory_unlock(475130)"); e != nil {
			_ = lock.Conn().Close(cleanup)
		}
	}()
	// Allow a disconnected worker to stop its child and bounded (8s) outbound requests
	// before takeover. The per-request DB fence also prevents resumed old work from emitting traffic.
	var recent bool
	if err = lock.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM scan_jobs WHERE status='running' AND heartbeat_at>now()-interval '15 seconds')").Scan(&recent); err != nil {
		return err
	}
	if recent {
		return nil
	}
	// With the global lock acquired and the drain window elapsed, recover interrupted records.
	if err = s.recoverInterruptedScans(ctx, lock); err != nil {
		return err
	}
	if err = s.enqueueDueScans(ctx, time.Now()); err != nil {
		return err
	}
	work, err := s.claimScan(ctx, lock.Conn().PgConn().PID())
	if err != nil {
		return err
	}
	if work != nil {
		s.executeScan(ctx, lock, work, cfg)
	}
	return nil
}

func (s *Server) recoverInterruptedScans(ctx context.Context, lock *pgxpool.Conn) error {
	_, err := lock.Exec(ctx, "UPDATE scan_jobs SET status=CASE WHEN cancel_requested THEN 'cancelled' ELSE 'incomplete' END,reason='Worker sebelumnya terputus; jalankan ulang bila diperlukan',finished_at=now() WHERE status='running'")
	return err
}
