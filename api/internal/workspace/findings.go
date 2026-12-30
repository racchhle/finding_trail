package workspace

import (
	"encoding/json"
	"strings"

	"github.com/gin-gonic/gin"
)

type Finding struct {
	WorkflowVersion int     `json:"workflowVersion"`
	RetestCriteria  string  `json:"retestCriteria"`
	ActiveRetestID  string  `json:"activeRetestId"`
	ID              string  `json:"id"`
	AssetID         string  `json:"assetId"`
	Title           string  `json:"title"`
	Endpoint        string  `json:"endpoint"`
	Description     string  `json:"description"`
	Impact          string  `json:"impact"`
	Recommendation  string  `json:"recommendation"`
	AssignedTo      string  `json:"assignedTo"`
	CatalogID       string  `json:"catalogId"`
	CatalogSeverity string  `json:"catalogSeverity"`
	CatalogVersion  string  `json:"catalogVersion"`
	Severity        string  `json:"severity"`
	RatingReason    string  `json:"ratingReason"`
	Status          string  `json:"status"`
	SourceSeverity  *string `json:"sourceSeverity"`
}
type findingInput struct {
	AssetID        string `json:"assetId"`
	Title          string `json:"title"`
	Endpoint       string `json:"endpoint"`
	Description    string `json:"description"`
	Impact         string `json:"impact"`
	Recommendation string `json:"recommendation"`
	AssignedTo     string `json:"assignedTo"`
	CatalogID      string `json:"catalogId"`
	Severity       string `json:"severity"`
	RatingReason   string `json:"ratingReason"`
}

const findingJSON = `jsonb_build_object('id',f.id,'assetId',f.asset_id,'title',f.title,'endpoint',f.endpoint,'description',f.description,'impact',f.impact,'recommendation',f.recommendation,'assignedTo',coalesce(f.assigned_to,''),'catalogId',f.catalog_id,'catalogSeverity',f.catalog_severity,'catalogVersion',f.catalog_version,'severity',f.severity,'ratingReason',f.rating_reason,'status',f.status,'workflowVersion',f.workflow_version,'retestCriteria',f.retest_criteria,'activeRetestId',coalesce(f.active_retest_id::text,''),'closedAt',f.closed_at,'source',f.source,'templateId',f.template_id,'sourceEndpoint',f.source_endpoint,'sourceSeverity',f.source_severity,'createdAt',f.created_at,'updatedAt',f.updated_at)`

func (s *Server) findings(c *gin.Context) {
	query := `SELECT ` + findingTriageJSON + ` FROM findings f` + findingTriageJoin + ` WHERE f.project_id=$1 AND ($2='pentester' OR (f.assigned_to=$3 AND f.status<>'draft'))`
	args := []any{c.Param("projectID"), c.GetString("role"), subject(c)}
	if asset := c.Query("assetId"); asset != "" {
		if !uuid.MatchString(asset) {
			fail(c, 400, "ID aset tidak valid")
			return
		}
		query += " AND EXISTS (SELECT 1 FROM finding_affected_assets a WHERE a.finding_id=f.id AND a.asset_id=$4)"
		args = append(args, asset)
	}
	order := "f.created_at DESC,f.id"
	switch c.Query("view") {
	case "", "all":
	case "priority":
		query += " AND t.id IS NOT NULL"
		order = "t.priority,t.score DESC,f.follow_up_due_at NULLS LAST,f.created_at DESC,f.id"
	case "overdue":
		query += " AND " + findingOverdue
		order = "f.follow_up_due_at,t.priority,t.score DESC,f.id"
	default:
		fail(c, 400, "Tampilan daftar temuan tidak valid")
		return
	}
	s.list(c, query+" ORDER BY "+order, args...)
}
func (s *Server) findingAccess(c *gin.Context) {
	if !uuid.MatchString(c.Param("findingID")) {
		fail(c, 404, "Temuan tidak ditemukan")
		return
	}
	var raw []byte
	err := s.DB.QueryRow(c.Request.Context(), `SELECT `+findingTriageJSON+` FROM findings f`+findingTriageJoin+` WHERE f.id=$1 AND f.project_id=$2 AND ($3='pentester' OR (f.assigned_to=$4 AND f.status<>'draft'))`, c.Param("findingID"), c.Param("projectID"), c.GetString("role"), subject(c)).Scan(&raw)
	if err != nil {
		if isMissing(err) {
			fail(c, 404, "Temuan tidak ditemukan")
		} else {
			dbFail(c, err)
		}
		return
	}
	var f Finding
	if err = json.Unmarshal(raw, &f); err != nil {
		dbFail(c, err)
		return
	}
	c.Set("finding", f)
	c.Set("findingJSON", json.RawMessage(raw))
	c.Next()
}
func (s *Server) finding(c *gin.Context) { c.JSON(200, c.MustGet("findingJSON")) }
func (s *Server) findingInput(c *gin.Context) (findingInput, CatalogEntry, bool) {
	var input findingInput
	if !bind(c, &input) {
		return input, CatalogEntry{}, false
	}
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" || len(input.Title) > 200 || !uuid.MatchString(input.AssetID) || !severity(input.Severity) || len(input.Endpoint) > 2000 || len(input.Description) > 16000 || len(input.Impact) > 16000 || len(input.Recommendation) > 16000 || len(input.RatingReason) > 4000 || (input.AssignedTo != "" && !uuid.MatchString(input.AssignedTo)) {
		fail(c, 400, "Judul, aset, severity, atau panjang data tidak valid")
		return input, CatalogEntry{}, false
	}
	var entry CatalogEntry
	if input.CatalogID != "" {
		var exists bool
		entry, exists = catalogByID[input.CatalogID]
		if !exists {
			fail(c, 400, "Kategori VRT tidak dikenal")
			return input, entry, false
		}
	}
	var assetOK, memberOK bool
	err := s.DB.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM assets WHERE id=$1 AND project_id=$2),($3='' OR EXISTS(SELECT 1 FROM members WHERE project_id=$2 AND subject=$3 AND role='developer'))`, input.AssetID, c.Param("projectID"), input.AssignedTo).Scan(&assetOK, &memberOK)
	if err != nil {
		dbFail(c, err)
		return input, entry, false
	}
	if !assetOK || !memberOK {
		fail(c, 400, "Aset harus dalam scope dan penanggung jawab harus developer project ini")
		return input, entry, false
	}
	input.Title = Redact(input.Title)
	input.Endpoint = Redact(input.Endpoint)
	input.Description = Redact(input.Description)
	input.Impact = Redact(input.Impact)
	input.Recommendation = Redact(input.Recommendation)
	input.RatingReason = Redact(input.RatingReason)
	return input, entry, true
}
func (s *Server) createFinding(c *gin.Context) {
	if !pentester(c) {
		return
	}
	in, entry, ok := s.findingInput(c)
	if !ok {
		return
	}
	var id string
	err := s.DB.QueryRow(c.Request.Context(), `INSERT INTO findings(project_id,asset_id,title,endpoint,description,impact,recommendation,assigned_to,catalog_id,catalog_severity,catalog_version,severity,rating_reason) VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9,$10,$11,$12,$13) RETURNING id::text`, c.Param("projectID"), in.AssetID, in.Title, in.Endpoint, in.Description, in.Impact, in.Recommendation, in.AssignedTo, in.CatalogID, entry.Severity, catalogVersion, in.Severity, in.RatingReason).Scan(&id)
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(201, gin.H{"id": id})
}
func (s *Server) updateFinding(c *gin.Context) {
	if !pentester(c) {
		return
	}
	in, entry, ok := s.findingInput(c)
	if !ok {
		return
	}
	tag, err := s.DB.Exec(c.Request.Context(), `UPDATE findings SET asset_id=$1,title=$2,endpoint=$3,description=$4,impact=$5,recommendation=$6,assigned_to=NULLIF($7,''),catalog_id=$8,catalog_severity=$9,catalog_version=$10,severity=$11,rating_reason=$12,updated_at=now() WHERE id=$13 AND project_id=$14 AND status='draft'`, in.AssetID, in.Title, in.Endpoint, in.Description, in.Impact, in.Recommendation, in.AssignedTo, in.CatalogID, entry.Severity, catalogVersion, in.Severity, in.RatingReason, c.Param("findingID"), c.Param("projectID"))
	if err != nil {
		dbFail(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(c, 409, "Hanya draf yang dapat diubah")
		return
	}
	c.JSON(200, gin.H{"id": c.Param("findingID")})
}
func (s *Server) validations(c *gin.Context) {
	s.list(c, `SELECT jsonb_build_object('id',id,'decision',decision,'note',note,'actor',actor,'createdAt',created_at) FROM validations WHERE finding_id=$1 ORDER BY created_at,id`, c.Param("findingID"))
}
func (s *Server) validateFinding(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if !bind(c, &input) {
		return
	}
	input.Note = strings.TrimSpace(input.Note)
	if (input.Decision != "confirmed" && input.Decision != "false_positive") || input.Note == "" || len(input.Note) > 4000 {
		fail(c, 400, "Keputusan validasi dan alasan wajib diisi")
		return
	}
	tx, ok := s.lockPentesterProject(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	defer tx.Rollback(ctx)
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT `+findingJSON+` FROM findings f WHERE id=$1 AND project_id=$2 FOR UPDATE`, c.Param("findingID"), c.Param("projectID")).Scan(&raw)
	if err != nil {
		dbFail(c, err)
		return
	}
	var f Finding
	if err = json.Unmarshal(raw, &f); err != nil {
		dbFail(c, err)
		return
	}
	if f.Status != "draft" {
		fail(c, 409, "Temuan sudah divalidasi")
		return
	}
	autoAssigned := false
	if input.Decision == "confirmed" {
		if strings.TrimSpace(f.Description) == "" || strings.TrimSpace(f.Impact) == "" || strings.TrimSpace(f.Recommendation) == "" {
			fail(c, 400, "Lengkapi kondisi, dampak, dan rekomendasi")
			return
		}
		var assignee string
		err = tx.QueryRow(ctx, `SELECT coalesce(m.subject,'') FROM assets a LEFT JOIN members m
			ON m.project_id=a.project_id AND m.subject=coalesce(nullif($3,''),a.triage_owner) AND m.role='developer'
			WHERE a.project_id=$1 AND a.id=$2`, c.Param("projectID"), f.AssetID, f.AssignedTo).Scan(&assignee)
		if err != nil {
			dbFail(c, err)
			return
		}
		if assignee == "" {
			fail(c, 400, "Pilih developer penanggung jawab di draf atau atur penanggung jawab pada scope aset")
			return
		}
		autoAssigned = f.AssignedTo == ""
		f.AssignedTo = assignee
		if (f.CatalogID == "" || f.CatalogSeverity == "" || f.CatalogSeverity != f.Severity || f.Severity == "high" || f.Severity == "critical") && strings.TrimSpace(f.RatingReason) == "" {
			fail(c, 400, "Alasan severity wajib untuk rating manual, penyimpangan katalog, dan High/Critical")
			return
		}
		if f.Severity == "high" || f.Severity == "critical" {
			var count int
			if err = tx.QueryRow(c.Request.Context(), "SELECT count(*) FROM evidence WHERE finding_id=$1", f.ID).Scan(&count); err != nil {
				dbFail(c, err)
				return
			}
			if count == 0 {
				fail(c, 400, "High/Critical wajib memiliki bukti yang sudah ditinjau")
				return
			}
		}
	}
	_, err = tx.Exec(ctx, "INSERT INTO validations(finding_id,decision,note,actor) VALUES($1,$2,$3,$4)", f.ID, input.Decision, Redact(input.Note), subject(c))
	if err == nil {
		_, err = tx.Exec(ctx, `UPDATE findings f SET status=$1,assigned_to=NULLIF($3,''),workflow_version=workflow_version+1,updated_at=now(),
			follow_up_due_at=CASE WHEN $1='confirmed' THEN now()+make_interval(hours => finding_follow_up_hours(
				(SELECT priority FROM risk_findings WHERE id=f.id AND project_id=f.project_id))) END WHERE f.id=$2`,
			input.Decision, f.ID, f.AssignedTo)
	}
	if err == nil && autoAssigned {
		_, err = tx.Exec(ctx, `INSERT INTO finding_events(finding_id,kind,actor,from_status,to_status,note,assignee)
			VALUES($1,'assignment',$2,'confirmed','confirmed','Ditugaskan otomatis kepada penanggung jawab aset.',$3)`,
			f.ID, subject(c), f.AssignedTo)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(201, gin.H{"id": f.ID, "status": input.Decision})
}
