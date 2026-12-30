package workspace

import "github.com/gin-gonic/gin"

const findingTriageJoin = ` LEFT JOIN risk_findings t ON t.project_id=f.project_id AND t.id=f.id`
const findingOverdue = `(f.status IN ('confirmed','in_progress','ready_for_retest') AND f.follow_up_due_at < now())`
const findingTriageJSON = findingJSON + ` || jsonb_build_object('triage',CASE WHEN t.id IS NOT NULL THEN
	jsonb_build_object('priority',t.priority,'score',t.score,'criticality',t.criticality,'exposure',t.exposure,
		'confidence',t.source_confidence,'reviewedEvidence',t.reviewed_evidence,'environment',t.environment) END,
	'followUpDueAt',f.follow_up_due_at,'followUpOverdue',coalesce(` + findingOverdue + `,false))`

type assetTriagePolicy struct {
	Criticality string `json:"criticality"`
	Exposure    string `json:"exposure"`
	Owner       string `json:"owner"`
	Version     int    `json:"version"`
}

func (s *Server) assetTriage(c *gin.Context) {
	if !pentester(c) {
		return
	}
	if !uuid.MatchString(c.Param("assetID")) {
		fail(c, 404, "Aset scope tidak ditemukan")
		return
	}
	var policy assetTriagePolicy
	err := s.DB.QueryRow(c.Request.Context(), `SELECT a.triage_criticality,a.triage_exposure,coalesce(m.subject,''),a.triage_version
		FROM assets a LEFT JOIN members m ON m.project_id=a.project_id AND m.subject=a.triage_owner AND m.role='developer'
		WHERE a.project_id=$1 AND a.id=$2`, c.Param("projectID"), c.Param("assetID")).
		Scan(&policy.Criticality, &policy.Exposure, &policy.Owner, &policy.Version)
	if isMissing(err) {
		fail(c, 404, "Aset scope tidak ditemukan")
		return
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, policy)
}

func (s *Server) updateAssetTriage(c *gin.Context) {
	if !pentester(c) {
		return
	}
	if !uuid.MatchString(c.Param("assetID")) {
		fail(c, 404, "Aset scope tidak ditemukan")
		return
	}
	var input struct {
		Criticality string `json:"criticality"`
		Exposure    string `json:"exposure"`
		Owner       string `json:"owner"`
		Version     *int   `json:"version"`
	}
	if !bindLimit(c, &input, 4096) {
		return
	}
	if (input.Criticality != "standard" && input.Criticality != "critical") ||
		(input.Exposure != "unknown" && input.Exposure != "internal" && input.Exposure != "public") ||
		(input.Owner != "" && !uuid.MatchString(input.Owner)) || input.Version == nil ||
		*input.Version < 0 || *input.Version >= 2147483647 {
		fail(c, 400, "Pengaturan triase atau versinya tidak valid")
		return
	}
	tx, ok := s.lockPentesterProject(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	defer tx.Rollback(ctx)
	project, asset := c.Param("projectID"), c.Param("assetID")
	var version int
	err := tx.QueryRow(ctx, `SELECT triage_version FROM assets WHERE project_id=$1 AND id=$2`, project, asset).Scan(&version)
	if isMissing(err) {
		fail(c, 404, "Aset scope tidak ditemukan")
		return
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	if version != *input.Version {
		fail(c, 409, "Pengaturan triase telah berubah. Muat ulang sebelum menyimpan.")
		return
	}
	if input.Owner != "" {
		var allowed bool
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM members WHERE project_id=$1 AND subject=$2 AND role='developer')", project, input.Owner).Scan(&allowed)
		if err != nil {
			dbFail(c, err)
			return
		}
		if !allowed {
			fail(c, 400, "Penanggung jawab harus developer project ini")
			return
		}
	}
	_, err = tx.Exec(ctx, `UPDATE assets SET triage_criticality=$3,triage_exposure=$4,triage_owner=NULLIF($5,''),triage_version=triage_version+1
		WHERE project_id=$1 AND id=$2`, project, asset, input.Criticality, input.Exposure, input.Owner)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, assetTriagePolicy{Criticality: input.Criticality, Exposure: input.Exposure, Owner: input.Owner, Version: version + 1})
}
