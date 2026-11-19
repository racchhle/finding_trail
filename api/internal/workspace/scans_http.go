package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"golang.org/x/net/publicsuffix"
)

const scanJobJSON = `jsonb_build_object('id',j.id,'projectId',j.project_id,'scheduleId',j.schedule_id,'targets',j.targets,'profileId',j.profile_id,'trigger',j.trigger,'status',j.status,'cancelRequested',j.cancel_requested,'reason',j.reason,'requests',j.requests,'resultCount',j.result_count,'inventoryNote',j.inventory_note,'scannerVersion',j.scanner_version,'templateVersion',j.template_version,'createdAt',j.created_at,'startedAt',j.started_at,'finishedAt',j.finished_at,'heartbeatAt',j.heartbeat_at)`
const scanScheduleJSON = `jsonb_build_object('id',j.id,'targets',j.targets,'profileId',j.profile_id,'frequency',j.frequency,'clock',j.clock,'weekday',j.weekday,'enabled',j.enabled,'nextRunAt',j.next_run_at,'reason',j.reason,'version',j.version)`

type scanInput struct {
	AssetIDs  []string `json:"assetIds"`
	ProfileID string   `json:"profileId"`
}
type scheduleInput struct {
	scanInput
	Frequency string `json:"frequency"`
	Clock     string `json:"clock"`
	Weekday   int    `json:"weekday"`
	Enabled   bool   `json:"enabled"`
	Version   int    `json:"version"`
}

func (s *Server) scanMutation(c *gin.Context) (pgx.Tx, bool) {
	if !pentester(c) {
		return nil, false
	}
	tx, err := s.DB.Begin(c.Request.Context())
	if err != nil {
		dbFail(c, err)
		return nil, false
	}
	ok := false
	defer func() {
		if !ok {
			tx.Rollback(c.Request.Context())
		}
	}()
	var project, role string
	err = tx.QueryRow(c.Request.Context(), "SELECT id::text FROM projects WHERE id=$1 FOR UPDATE", c.Param("projectID")).Scan(&project)
	if err == nil {
		err = tx.QueryRow(c.Request.Context(), "SELECT role FROM members WHERE project_id=$1 AND subject=$2", project, subject(c)).Scan(&role)
	}
	if isMissing(err) {
		fail(c, 404, "Project tidak ditemukan")
		return nil, false
	}
	if err != nil {
		dbFail(c, err)
		return nil, false
	}
	if role != "pentester" {
		fail(c, 403, "Tindakan ini memerlukan peran pentester")
		return nil, false
	}
	ok = true
	return tx, true
}
func loadScanTargets(ctx context.Context, tx pgx.Tx, project string, input scanInput) ([]ScanTarget, error) {
	if input.ProfileID != scanProfile || len(input.AssetIDs) < 1 || len(input.AssetIDs) > 10 {
		return nil, errors.New("Pilih profil HTTP baseline dan 1 sampai 10 aset scope")
	}
	assets := []ScopeAsset{}
	for _, id := range input.AssetIDs {
		if !uuid.MatchString(id) {
			return nil, errors.New("Aset scan tidak valid")
		}
		var a ScopeAsset
		err := tx.QueryRow(ctx, "SELECT id::text,kind,value,environment,ports,path FROM assets WHERE project_id=$1 AND id=$2", project, id).Scan(&a.ID, &a.Kind, &a.Value, &a.Environment, &a.Ports, &a.Path)
		if err != nil {
			return nil, errors.New("Aset tidak ditemukan dalam scope project")
		}
		assets = append(assets, a)
	}
	return scanTargets(assets)
}
func scanQueueRoom(ctx context.Context, tx pgx.Tx, project string) (bool, error) {
	var count int
	err := tx.QueryRow(ctx, "SELECT count(*) FROM scan_jobs WHERE project_id=$1 AND status IN ('queued','running')", project).Scan(&count)
	return count < 5, err
}
func insertScan(ctx context.Context, tx pgx.Tx, project, actor, trigger string, schedule *string, targets []ScanTarget) (string, error) {
	raw, err := json.Marshal(targets)
	if err != nil {
		return "", err
	}
	var id string
	err = tx.QueryRow(ctx, `INSERT INTO scan_jobs(project_id,actor,trigger,schedule_id,targets,profile_id) VALUES($1,$2,$3,$4,$5,$6) RETURNING id::text`, project, actor, trigger, schedule, raw, scanProfile).Scan(&id)
	return id, err
}
func (s *Server) createScan(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input scanInput
	if !bindLimit(c, &input, 8192) {
		return
	}
	tx, ok := s.scanMutation(c)
	if !ok {
		return
	}
	defer tx.Rollback(c.Request.Context())
	targets, err := loadScanTargets(c.Request.Context(), tx, c.Param("projectID"), input)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	room, err := scanQueueRoom(c.Request.Context(), tx, c.Param("projectID"))
	if err != nil {
		dbFail(c, err)
		return
	}
	if !room {
		fail(c, 409, "Maksimal 5 pekerjaan scan belum selesai per project")
		return
	}
	id, err := insertScan(c.Request.Context(), tx, c.Param("projectID"), subject(c), "manual", nil, targets)
	if err == nil {
		err = tx.Commit(c.Request.Context())
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(202, gin.H{"id": id, "status": "queued"})
}
func (s *Server) scans(c *gin.Context) {
	if !pentester(c) {
		return
	}
	query := "SELECT " + scanJobJSON + " FROM scan_jobs j WHERE j.project_id=$1"
	args := []any{c.Param("projectID")}
	if asset := c.Query("assetId"); asset != "" {
		if !uuid.MatchString(asset) {
			fail(c, 400, "ID aset tidak valid")
			return
		}
		query += " AND j.targets @> jsonb_build_array(jsonb_build_object('asset',jsonb_build_object('id',$2::text)))"
		args = append(args, asset)
	}
	s.list(c, query+" ORDER BY j.created_at DESC,j.id", args...)
}
func uniqueResultSubdomains(endpoints []string) int {
	hosts := make(map[string]struct{})
	for _, endpoint := range endpoints {
		target, err := parseNucleiTarget(endpoint, "")
		if err != nil {
			continue
		}
		if _, err := netip.ParseAddr(target.Host); err == nil {
			continue
		}
		root, err := publicsuffix.EffectiveTLDPlusOne(target.Host)
		if err == nil && root != target.Host {
			hosts[target.Host] = struct{}{}
		}
	}
	return len(hosts)
}

func (s *Server) scanDetail(c *gin.Context) {
	if !pentester(c) {
		return
	}
	if !uuid.MatchString(c.Param("scanID")) {
		fail(c, 404, "Scan tidak ditemukan")
		return
	}
	var job json.RawMessage
	var endpoints []string
	err := s.DB.QueryRow(c.Request.Context(), "SELECT "+scanJobJSON+`, ARRAY(
		SELECT DISTINCT r.endpoint FROM scan_results r WHERE r.project_id=j.project_id AND r.scan_id=j.id
	) FROM scan_jobs j WHERE j.project_id=$1 AND j.id=$2`, c.Param("projectID"), c.Param("scanID")).Scan(&job, &endpoints)
	if isMissing(err) {
		fail(c, 404, "Scan tidak ditemukan")
		return
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	limit, offset := 50, 0
	for _, p := range []struct {
		name string
		dst  *int
		max  int
	}{{"limit", &limit, 100}, {"offset", &offset, 100000}} {
		if v := c.Query(p.name); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 0 || n > p.max || (p.name == "limit" && n == 0) {
				fail(c, 400, "Pagination tidak valid")
				return
			}
			*p.dst = n
		}
	}
	rows, err := s.DB.Query(c.Request.Context(), `SELECT jsonb_build_object('id',id,'findingId',finding_id,'assetId',asset_id,'title',title,'severity',severity,'endpoint',endpoint,'templateId',template_id,'created',created,'observedAt',observed_at) FROM scan_results WHERE project_id=$1 AND scan_id=$2 ORDER BY observed_at,id LIMIT $3 OFFSET $4`, c.Param("projectID"), c.Param("scanID"), limit+1, offset)
	if err != nil {
		dbFail(c, err)
		return
	}
	defer rows.Close()
	items := []json.RawMessage{}
	for rows.Next() {
		var item json.RawMessage
		if err = rows.Scan(&item); err != nil {
			dbFail(c, err)
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		dbFail(c, err)
		return
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	c.JSON(200, gin.H{"job": job, "items": items, "hasMore": more, "uniqueSubdomainCount": uniqueResultSubdomains(endpoints)})
}
func (s *Server) cancelScan(c *gin.Context) {
	if !uuid.MatchString(c.Param("scanID")) {
		fail(c, 404, "Scan tidak ditemukan")
		return
	}
	tx, ok := s.scanMutation(c)
	if !ok {
		return
	}
	defer tx.Rollback(c.Request.Context())
	var status string
	err := tx.QueryRow(c.Request.Context(), "SELECT status FROM scan_jobs WHERE project_id=$1 AND id=$2 FOR UPDATE", c.Param("projectID"), c.Param("scanID")).Scan(&status)
	if isMissing(err) {
		fail(c, 404, "Scan tidak ditemukan")
		return
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	if status != "queued" && status != "running" && status != "cancelled" {
		fail(c, 409, "Scan sudah berakhir")
		return
	}
	_, err = tx.Exec(c.Request.Context(), `UPDATE scan_jobs SET cancel_requested=true,status=CASE WHEN status='queued' THEN 'cancelled' ELSE status END,finished_at=CASE WHEN status='queued' THEN now() ELSE finished_at END WHERE id=$1`, c.Param("scanID"))
	if err == nil {
		err = tx.Commit(c.Request.Context())
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, gin.H{"cancelRequested": true})
}
func (s *Server) scanSchedules(c *gin.Context) {
	if !pentester(c) {
		return
	}
	s.list(c, "SELECT "+scanScheduleJSON+" FROM scan_schedules j WHERE j.project_id=$1 ORDER BY j.created_at DESC,j.id", c.Param("projectID"))
}
func (s *Server) saveScanSchedule(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input scheduleInput
	if !bindLimit(c, &input, 8192) {
		return
	}
	next, err := nextScanTime(time.Now(), input.Frequency, input.Clock, input.Weekday)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	id := c.Param("scheduleID")
	if id != "" && !uuid.MatchString(id) {
		fail(c, 404, "Jadwal tidak ditemukan")
		return
	}
	tx, ok := s.scanMutation(c)
	if !ok {
		return
	}
	defer tx.Rollback(c.Request.Context())
	targets, err := loadScanTargets(c.Request.Context(), tx, c.Param("projectID"), input.scanInput)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	raw, _ := json.Marshal(targets)
	if id == "" {
		var count int
		if err = tx.QueryRow(c.Request.Context(), "SELECT count(*) FROM scan_schedules WHERE project_id=$1", c.Param("projectID")).Scan(&count); err != nil {
			dbFail(c, err)
			return
		}
		if count >= 20 {
			fail(c, 409, "Maksimal 20 jadwal per project")
			return
		}
		err = tx.QueryRow(c.Request.Context(), `INSERT INTO scan_schedules(project_id,actor,targets,profile_id,frequency,clock,weekday,enabled,next_run_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id::text`, c.Param("projectID"), subject(c), raw, scanProfile, input.Frequency, input.Clock, input.Weekday, input.Enabled, next).Scan(&id)
	} else {
		var version int
		err = tx.QueryRow(c.Request.Context(), "SELECT version FROM scan_schedules WHERE project_id=$1 AND id=$2 FOR UPDATE", c.Param("projectID"), id).Scan(&version)
		if isMissing(err) {
			fail(c, 404, "Jadwal tidak ditemukan")
			return
		}
		if err != nil {
			dbFail(c, err)
			return
		}
		if version != input.Version {
			fail(c, 409, "Jadwal berubah; muat ulang sebelum menyimpan")
			return
		}
		_, err = tx.Exec(c.Request.Context(), `UPDATE scan_schedules SET actor=$3,targets=$4,profile_id=$5,frequency=$6,clock=$7,weekday=$8,enabled=$9,next_run_at=$10,version=version+1,reason='' WHERE project_id=$1 AND id=$2`, c.Param("projectID"), id, subject(c), raw, scanProfile, input.Frequency, input.Clock, input.Weekday, input.Enabled, next)
	}
	if err == nil {
		err = tx.Commit(c.Request.Context())
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, gin.H{"id": id})
}

func (s *Server) scanSettings(c *gin.Context) {
	if !pentester(c) {
		return
	}
	cfg, err := ScanConfigFromEnv()
	if err != nil {
		fail(c, 503, "Konfigurasi scan belum tersedia")
		return
	}
	c.JSON(200, gin.H{"profileId": scanProfile, "rate": cfg.Rate, "concurrency": cfg.Concurrency, "timeoutSeconds": int(cfg.Timeout.Seconds()), "maxTargets": 10, "maxQueued": 5})
}
