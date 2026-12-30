package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"

	"finding_trail/api/internal/auth"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message})
}
func subject(c *gin.Context) string { return c.MustGet("user").(auth.User).Subject }
func pentester(c *gin.Context) bool {
	if c.GetString("role") != "pentester" {
		fail(c, 403, "Tindakan ini memerlukan peran pentester")
		return false
	}
	return true
}
func (s *Server) lockPentesterProject(c *gin.Context) (pgx.Tx, bool) {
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
func bind(c *gin.Context, dst any) bool { return bindLimit(c, dst, 3<<20) }
func bindLimit(c *gin.Context, dst any, maxBytes int64) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		fail(c, 400, "Data tidak valid atau melebihi batas ukuran")
		return false
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		fail(c, 400, "Kirim satu objek JSON")
		return false
	}
	return true
}
func dbFail(c *gin.Context, err error) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			fail(c, 409, "Data yang sama sudah ada")
			return
		case "23503", "23514", "22P02":
			fail(c, 400, "Referensi atau nilai data tidak valid")
			return
		}
	}
	log.Print("Workspace database operation failed")
	fail(c, 500, "Operasi database gagal")
}
func (s *Server) list(c *gin.Context, query string, args ...any) {
	limit := 50
	offset := 0
	if v := c.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			fail(c, 400, "Limit harus 1 sampai 100")
			return
		}
		limit = n
	}
	if v := c.Query("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 100000 {
			fail(c, 400, "Offset tidak valid")
			return
		}
		offset = n
	}
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	args = append(args, limit+1, offset)
	rows, err := s.DB.Query(c.Request.Context(), query, args...)
	if err != nil {
		dbFail(c, err)
		return
	}
	defer rows.Close()
	items := []json.RawMessage{}
	for rows.Next() {
		var raw json.RawMessage
		if err = rows.Scan(&raw); err != nil {
			dbFail(c, err)
			return
		}
		items = append(items, raw)
	}
	if err = rows.Err(); err != nil {
		dbFail(c, err)
		return
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	c.JSON(200, gin.H{"items": items, "hasMore": more})
}
func (s *Server) Register(g *gin.RouterGroup) {
	g.GET("/catalog", s.catalog)
	g.POST("/redactions", s.preview)
	g.GET("/projects", s.projects)
	g.POST("/projects", s.createProject)
	p := g.Group("/projects/:projectID", s.projectAccess)
	p.GET("", s.project)
	p.GET("/members", s.members)
	p.POST("/members", s.saveMember)
	p.GET("/summary", s.projectSummary)
	p.POST("/reports/pdf", s.exportReport)
	p.GET("/assessments", s.assessments)
	p.POST("/assessments", s.saveAssessment)
	p.GET("/assets", s.assets)
	p.POST("/assets", s.createAsset)
	p.DELETE("/assets/:assetID", s.deleteAsset)
	p.GET("/assets/:assetID/map", s.assetMap)
	p.GET("/assets/:assetID/triage", s.assetTriage)
	p.PUT("/assets/:assetID/triage", s.updateAssetTriage)
	p.GET("/assets/:assetID/subdomains", s.subdomainChildren)
	p.GET("/inventory", s.inventory)
	p.POST("/inventory/services", s.importService)
	p.POST("/inventory/port-reports", s.importPortReport)
	p.GET("/assets/:assetID/urls", s.inventoryURLs)
	p.POST("/assets/:assetID/urls", s.importURLs)
	p.GET("/assets/:assetID/urls/:urlID/evidence", s.urlEvidence)
	p.POST("/assets/:assetID/urls/:urlID/evidence", s.saveURLEvidence)
	p.GET("/assets/:assetID/urls/:urlID/evidence/:evidenceID/image", s.urlEvidenceImage)
	p.POST("/assets/:assetID/chaos", s.syncChaos)
	p.POST("/assets/:assetID/certificates", s.syncCertificates)
	p.POST("/assets/:assetID/subfinder", s.syncSubfinder)
	p.POST("/assets/:assetID/httpx", s.inspectHTTPX)
	p.GET("/inventory/history", s.inventoryHistory)
	p.POST("/inventory/ownership", s.reviewInventoryOwnership)
	p.GET("/inventory/cve-components", s.inventoryCVEComponents)
	p.GET("/assets/:assetID/exposure-history", s.exposureHistory)
	p.GET("/risk/environments", s.riskEnvironments)
	p.GET("/risk/details", s.riskDetails)
	p.POST("/inventory/preview", s.inventoryImport)
	p.POST("/inventory/resolve", s.resolveInventoryDNS)
	p.POST("/inventory/import", s.inventoryImport)
	p.POST("/assets/:assetID/map", s.importAssetIPs)
	p.POST("/imports/preview", s.previewNuclei)
	p.POST("/imports", s.importNuclei)
	p.GET("/scan-settings", s.scanSettings)
	p.GET("/scans", s.scans)
	p.POST("/scans", s.createScan)
	p.GET("/scans/:scanID", s.scanDetail)
	p.POST("/scans/:scanID/cancel", s.cancelScan)
	p.GET("/scan-schedules", s.scanSchedules)
	p.POST("/scan-schedules", s.saveScanSchedule)
	p.PUT("/scan-schedules/:scheduleID", s.saveScanSchedule)
	p.GET("/findings", s.findings)
	p.POST("/findings", s.createFinding)
	f := p.Group("/findings/:findingID", s.findingAccess)
	f.GET("", s.finding)
	f.GET("/links/:kind", s.findingLinks)
	f.PUT("/links/:kind/:target", s.changeFindingLink)
	f.DELETE("/links/:kind/:target", s.changeFindingLink)
	f.PUT("", s.updateFinding)
	f.GET("/report-evidence", s.reportEvidence)
	f.GET("/evidence", s.evidence)
	f.POST("/evidence", s.createEvidence)
	f.GET("/evidence/:evidenceID/file", s.evidenceFile)
	f.GET("/validations", s.validations)
	f.POST("/validations", s.validateFinding)
	f.GET("/activity", s.findingActivity)
	f.PUT("/assignment", s.assignFinding)
	f.PUT("/retest-criteria", s.setRetestCriteria)
	f.POST("/remediations", s.addRemediation)
	f.POST("/retest-requests", s.requestRetest)
	f.POST("/retests", s.recordRetest)
}
func (s *Server) projectAccess(c *gin.Context) {
	id := c.Param("projectID")
	if !uuid.MatchString(id) {
		fail(c, 404, "Project tidak ditemukan")
		return
	}
	var role string
	err := s.DB.QueryRow(c.Request.Context(), "SELECT role FROM members WHERE project_id=$1 AND subject=$2", id, subject(c)).Scan(&role)
	if err != nil {
		if isMissing(err) {
			fail(c, 404, "Project tidak ditemukan")
		} else {
			dbFail(c, err)
		}
		return
	}
	c.Set("role", role)
	c.Next()
}
