//go:build integration

package workspace

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"sync"
	"testing"
	"time"
)

func scanTestLock(t *testing.T, s *Server) *pgxpool.Conn {
	t.Helper()
	lock, err := s.DB.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = lock.Exec(context.Background(), "SELECT pg_advisory_lock(475130)"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = lock.Exec(context.Background(), "SELECT pg_advisory_unlock(475130)"); lock.Release() })
	return lock
}
func scanTestProject(t *testing.T) (*Server, string, string) {
	t.Helper()
	s, r := testServer(t)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Synthetic scan test"}, 201)["id"].(string)
	t.Cleanup(func() { s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p) })
	asset := call(t, r, alice, "POST", "/api/projects/"+p+"/assets", map[string]any{"kind": "api", "value": "https://scan.example.test/api", "environment": "test"}, 201)["id"].(string)
	return s, p, asset
}
func TestScanAPIAccessQueueAndSchedules(t *testing.T) {
	s, r := testServer(t)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Synthetic scan API"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p)
	base := "/api/projects/" + p
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": "https://scan.example.test/api", "environment": "test"}, 201)["id"].(string)
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": bob, "role": "developer"}, 201)
	input := map[string]any{"assetIds": []string{asset}, "profileId": scanProfile}
	for _, path := range []string{"/scans", "/scan-schedules"} {
		call(t, r, bob, "GET", base+path, nil, 403)
		call(t, r, outsider, "GET", base+path, nil, 404)
		call(t, r, bob, "POST", base+path, input, 403)
		call(t, r, outsider, "POST", base+path, input, 404)
	}
	call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": "arbitrary"}, 400)
	activeInput := map[string]any{"assetIds": []string{asset}, "profileId": safeInjectionScanProfile, "parameters": []string{"q"}}
	call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": safeInjectionScanProfile}, 400)
	call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": safeInjectionScanProfile, "parameters": []string{"token"}}, 400)
	call(t, r, alice, "POST", base+"/scan-schedules", activeInput, 400)
	activeID := call(t, r, alice, "POST", base+"/scans", activeInput, 202)["id"].(string)
	activeJob := call(t, r, alice, "GET", base+"/scans/"+activeID, nil, 200)["job"].(map[string]any)
	activeTargets := activeJob["targets"].([]any)
	if activeJob["profileId"] != safeInjectionScanProfile || activeTargets[0].(map[string]any)["parameters"].([]any)[0] != "q" {
		t.Fatalf("safe injection profile not persisted: %#v", activeJob)
	}
	activeDetail := call(t, r, alice, "GET", base+"/scans/"+activeID, nil, 200)
	events := activeDetail["events"].([]any)
	if len(events) != 1 || events[0].(map[string]any)["message"] != "Scan masuk antrean" {
		t.Fatalf("initial scan event not returned: %#v", activeDetail["events"])
	}
	call(t, r, alice, "POST", base+"/scans/"+activeID+"/cancel", nil, 200)
	nucleiInput := map[string]any{"assetIds": []string{asset}, "profileId": nucleiSQLiScanProfile, "parameters": []string{"id", "q"}}
	call(t, r, alice, "POST", base+"/scan-schedules", nucleiInput, 400)
	nucleiID := call(t, r, alice, "POST", base+"/scans", nucleiInput, 202)["id"].(string)
	nucleiJob := call(t, r, alice, "GET", base+"/scans/"+nucleiID, nil, 200)["job"].(map[string]any)
	nucleiTargets := nucleiJob["targets"].([]any)
	if nucleiJob["profileId"] != nucleiSQLiScanProfile || nucleiJob["templateVersion"] != nucleiSQLiScanProfile || len(nucleiTargets[0].(map[string]any)["parameters"].([]any)) != 2 {
		t.Fatalf("Nuclei SQLi profile not persisted: %#v", nucleiJob)
	}
	call(t, r, alice, "POST", base+"/scans/"+nucleiID+"/cancel", nil, 200)
	id := call(t, r, alice, "POST", base+"/scans", input, 202)["id"].(string)
	call(t, r, bob, "GET", base+"/scans/"+id, nil, 403)
	call(t, r, outsider, "GET", base+"/scans/"+id, nil, 404)
	call(t, r, bob, "POST", base+"/scans/"+id+"/cancel", nil, 403)
	call(t, r, alice, "GET", base+"/scans/10000000-0000-4000-8000-000000000099", nil, 404)
	call(t, r, alice, "POST", base+"/scans/"+id+"/cancel", nil, 200)
	call(t, r, alice, "POST", base+"/scans/"+id+"/cancel", nil, 200)
	if call(t, r, alice, "GET", base+"/scans/"+id, nil, 200)["job"].(map[string]any)["status"] != "cancelled" {
		t.Fatal("queued cancellation failed")
	}
	for i := 0; i < 5; i++ {
		call(t, r, alice, "POST", base+"/scans", input, 202)
	}
	call(t, r, alice, "POST", base+"/scans", input, 409)
	schedule := map[string]any{"assetIds": []string{asset}, "profileId": scanProfile, "frequency": "weekly", "clock": "09:30", "weekday": 1, "enabled": true}
	sid := call(t, r, alice, "POST", base+"/scan-schedules", schedule, 200)["id"].(string)
	schedule["version"] = 0
	call(t, r, alice, "PUT", base+"/scan-schedules/"+sid, schedule, 409)
	schedule["version"] = 1
	schedule["enabled"] = false
	call(t, r, alice, "PUT", base+"/scan-schedules/"+sid, schedule, 200)
	call(t, r, alice, "PUT", base+"/scan-schedules/"+sid, schedule, 409)
}
func TestScanSchedulerCatchupAndRevocation(t *testing.T) {
	s, p, asset := scanTestProject(t)
	ctx := context.Background()
	lock := scanTestLock(t, s)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	targets, err := loadScanTargets(ctx, tx, p, scanInput{AssetIDs: []string{asset}, ProfileID: scanProfile})
	tx.Rollback(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Create through normal API rather than bypassing schedule validation.
	_, r := testServer(t)
	base := "/api/projects/" + p
	input := map[string]any{"assetIds": []string{asset}, "profileId": scanProfile, "frequency": "daily", "clock": "09:00", "weekday": 0, "enabled": true}
	sid := call(t, r, alice, "POST", base+"/scan-schedules", input, 200)["id"].(string)
	now := time.Now().UTC()
	if _, err = s.DB.Exec(ctx, "UPDATE scan_schedules SET next_run_at=$2 WHERE id=$1", sid, now.Add(-72*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- s.enqueueDueScans(ctx, now) }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var count int
	var next time.Time
	s.DB.QueryRow(ctx, "SELECT count(*) FROM scan_jobs WHERE schedule_id=$1", sid).Scan(&count)
	s.DB.QueryRow(ctx, "SELECT next_run_at FROM scan_schedules WHERE id=$1", sid).Scan(&next)
	if count != 1 || !next.After(now) {
		t.Fatal("missed schedules flooded the queue")
	}
	if _, err = s.DB.Exec(ctx, "UPDATE assets SET path='/api/narrower' WHERE id=$1", asset); err != nil {
		t.Fatal(err)
	}
	work, err := s.claimScan(ctx, lock.Conn().PgConn().PID())
	if err != nil || work != nil {
		t.Fatal("changed snapshot dispatched", err)
	}
	if _, err = s.DB.Exec(ctx, "UPDATE assets SET path='' WHERE id=$1", asset); err != nil {
		t.Fatal(err)
	}
	tx, err = s.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = insertScan(ctx, tx, p, alice, "manual", nil, targets); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.Exec(ctx, "UPDATE members SET role='developer' WHERE project_id=$1 AND subject=$2", p, alice); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.Exec(ctx, "UPDATE scan_schedules SET next_run_at=$2 WHERE id=$1", sid, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err = s.enqueueDueScans(ctx, now); err != nil {
		t.Fatal(err)
	}
	var enabled bool
	s.DB.QueryRow(ctx, "SELECT enabled FROM scan_schedules WHERE id=$1", sid).Scan(&enabled)
	if enabled {
		t.Fatal("revoked actor schedule remained enabled")
	}
	work, err = s.claimScan(ctx, lock.Conn().PgConn().PID())
	if err != nil || work != nil {
		t.Fatal("revoked actor dispatched", err)
	}
}
func TestScanWorkerLockAndRecovery(t *testing.T) {
	s, p, asset := scanTestProject(t)
	ctx := context.Background()
	tx, _ := s.DB.Begin(ctx)
	targets, err := loadScanTargets(ctx, tx, p, scanInput{AssetIDs: []string{asset}, ProfileID: scanProfile})
	if err != nil {
		t.Fatal(err)
	}
	id, err := insertScan(ctx, tx, p, alice, "manual", nil, targets)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(ctx, "UPDATE scan_jobs SET status='running',started_at=now() WHERE id=$1", id)
	lock, err := s.DB.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	if _, err = lock.Exec(ctx, "SELECT pg_advisory_lock(475130)"); err != nil {
		t.Fatal(err)
	}
	if err = s.scanWorkerCycle(ctx, ScanConfig{}); err != nil {
		t.Fatal(err)
	}
	var status string
	s.DB.QueryRow(ctx, "SELECT status FROM scan_jobs WHERE id=$1", id).Scan(&status)
	if status != "running" {
		t.Fatal("second worker interfered")
	}
	if _, err = lock.Exec(ctx, "SELECT pg_advisory_unlock(475130)"); err != nil {
		t.Fatal(err)
	}
	if err = s.scanWorkerCycle(ctx, ScanConfig{}); err != nil {
		t.Fatal(err)
	}
	s.DB.QueryRow(ctx, "SELECT status FROM scan_jobs WHERE id=$1", id).Scan(&status)
	if status != "incomplete" {
		t.Fatal("interrupted work not recovered")
	}
}

func TestScanLostOwnerCannotClaim(t *testing.T) {
	s, p, asset := scanTestProject(t)
	ctx := context.Background()
	old := scanTestLock(t, s)
	pid := old.Conn().PgConn().PID()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	targets, err := loadScanTargets(ctx, tx, p, scanInput{AssetIDs: []string{asset}, ProfileID: scanProfile})
	if err != nil {
		t.Fatal(err)
	}
	id, err := insertScan(ctx, tx, p, alice, "manual", nil, targets)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var killed bool
	if err = s.DB.QueryRow(ctx, "SELECT pg_terminate_backend($1)", pid).Scan(&killed); err != nil || !killed {
		t.Fatal("failed to terminate synthetic lock session", err)
	}
	next := scanTestLock(t, s)
	work, err := s.claimScan(ctx, pid)
	if err != nil || work != nil {
		t.Fatal("disconnected owner claimed work", err)
	}
	work, err = s.claimScan(ctx, next.Conn().PgConn().PID())
	if err != nil || work == nil || work.ID != id {
		t.Fatal("new owner could not claim work", err)
	}
	if err = s.recoverInterruptedScans(ctx, old); err == nil {
		t.Fatal("disconnected owner recovered live work")
	}
	var status string
	if err = s.DB.QueryRow(ctx, "SELECT status FROM scan_jobs WHERE id=$1", id).Scan(&status); err != nil || status != "running" {
		t.Fatal("old owner corrupted new owner's job", err, status)
	}
}
func TestScanSchedulerDoesNotStarveEligibleProjects(t *testing.T) {
	s, p, asset := scanTestProject(t)
	ctx := context.Background()
	now := time.Now().UTC()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	targets, err := loadScanTargets(ctx, tx, p, scanInput{AssetIDs: []string{asset}, ProfileID: scanProfile})
	tx.Rollback(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(targets)
	if err != nil {
		t.Fatal(err)
	}
	// Five independent full projects, twenty due schedules each.
	for i := 0; i < 5; i++ {
		var blocked string
		if err = s.DB.QueryRow(ctx, "INSERT INTO projects(name) VALUES('Synthetic full scan queue') RETURNING id::text").Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", blocked) })
		if _, err = s.DB.Exec(ctx, "INSERT INTO members(project_id,subject,role) VALUES($1,$2,'pentester')", blocked, alice); err != nil {
			t.Fatal(err)
		}
		if _, err = s.DB.Exec(ctx, "INSERT INTO scan_jobs(project_id,actor,targets,profile_id,trigger) SELECT $1,$2,$3,$4,'manual' FROM generate_series(1,5)", blocked, alice, raw, scanProfile); err != nil {
			t.Fatal(err)
		}
		if _, err = s.DB.Exec(ctx, "INSERT INTO scan_schedules(project_id,actor,targets,profile_id,frequency,clock,weekday,enabled,next_run_at) SELECT $1,$2,$3,$4,'daily','09:00',0,true,$5 FROM generate_series(1,20)", blocked, alice, raw, scanProfile, now.Add(-48*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	var sid string
	if err = s.DB.QueryRow(ctx, "INSERT INTO scan_schedules(project_id,actor,targets,profile_id,frequency,clock,weekday,enabled,next_run_at) VALUES($1,$2,$3,$4,'daily','09:00',0,true,$5) RETURNING id::text", p, alice, raw, scanProfile, now.Add(-time.Hour)).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err = s.enqueueDueScans(ctx, now); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = s.DB.QueryRow(ctx, "SELECT count(*) FROM scan_jobs WHERE schedule_id=$1", sid).Scan(&count); err != nil || count != 1 {
		t.Fatal("eligible schedule starved by full queues", err, count)
	}
}

func TestScanProjectDeletionCascadesResults(t *testing.T) {
	s, p, asset := scanTestProject(t)
	ctx := context.Background()
	lock := scanTestLock(t, s)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	targets, err := loadScanTargets(ctx, tx, p, scanInput{AssetIDs: []string{asset}, ProfileID: scanProfile})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = insertScan(ctx, tx, p, alice, "manual", nil, targets); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	work, err := s.claimScan(ctx, lock.Conn().PgConn().PID())
	if err != nil || work == nil {
		t.Fatal(err)
	}
	row := parseNucleiRow([]byte(`{"template-id":"synthetic-cleanup","type":"http","matched-at":"https://scan.example.test/api/item","info":{"name":"Synthetic cleanup finding","severity":"info"}}`))
	if err = s.persistScanResult(ctx, work, row, targets[0]); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", p); err != nil {
		t.Fatal("project containing scan results could not be deleted", err)
	}
	var count int
	if err = s.DB.QueryRow(ctx, "SELECT count(*) FROM scan_results WHERE project_id=$1", p).Scan(&count); err != nil || count != 0 {
		t.Fatal("scan observations orphaned", err)
	}
}
