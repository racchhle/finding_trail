package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type reportInput struct {
	AssessmentID string   `json:"assessmentId"`
	FindingIDs   []string `json:"findingIds"`
	EvidenceIDs  []string `json:"evidenceIds"`
	Reviewed     bool     `json:"reviewed"`
}
type reportScope struct{ ID, Kind, Value, Environment, Ports, Path string }
type reportEvidence struct {
	ID, FindingID, Kind, Title, Text, Mime string
	CreatedAt                              time.Time
	Image                                  []byte `json:"-"`
}
type reportHistory struct {
	FindingID, Kind, Actor, Note, Reference, Criteria, Assignee, PreviousAssignee, FromStatus, ToStatus, RequestID string
	CreatedAt                                                                                                      time.Time
}
type reportFinding struct {
	Finding
	Source, TemplateID, SourceEndpoint string
	ClosedAt                           *time.Time
	Evidence                           []reportEvidence
	History                            []reportHistory
}
type reportDocument struct {
	Baseline          *assessment
	Name, Description string
	Generated         time.Time
	Scope             []reportScope
	Findings          []reportFinding
	Coverage          scanCoverage
}

type scanCoverage struct {
	Completed int `json:"completed"`
	Active    int `json:"active"`
	Stopped   int `json:"stopped"`
	Unscanned int `json:"unscanned"`
}

// Collapse repeated ports and older jobs before counting the current project scope.
const coverageSQL = `WITH latest AS (
 SELECT DISTINCT ON (t->'asset'->>'id') t->'asset'->>'id' AS asset_id,j.status
 FROM scan_jobs j CROSS JOIN LATERAL jsonb_array_elements(j.targets) t
 WHERE j.project_id=$1
 ORDER BY t->'asset'->>'id',j.created_at DESC,j.id
) SELECT jsonb_build_object(
 'completed',count(*) FILTER (WHERE l.status='completed'),
 'active',count(*) FILTER (WHERE l.status IN ('queued','running')),
 'stopped',count(*) FILTER (WHERE l.status IN ('incomplete','failed','cancelled')),
 'unscanned',count(*) FILTER (WHERE l.status IS NULL))
 FROM assets a LEFT JOIN latest l ON l.asset_id=a.id::text WHERE a.project_id=$1`

var errReportSelection = errors.New("selection unavailable")
var errReportLimit = errors.New("report limit exceeded")

func (s *Server) projectSummary(c *gin.Context) {
	var raw json.RawMessage
	err := s.DB.QueryRow(c.Request.Context(), `WITH visible AS (
 SELECT f.status,f.severity FROM findings f JOIN members m ON m.project_id=f.project_id
 WHERE f.project_id=$1 AND m.subject=$2 AND (m.role='pentester' OR (f.assigned_to=$2 AND f.status<>'draft'))
 ) SELECT jsonb_build_object('total',(SELECT count(*) FROM visible),'scopeCount',(SELECT count(*) FROM assets WHERE project_id=$1),
 'coverage',CASE WHEN EXISTS(SELECT 1 FROM members WHERE project_id=$1 AND subject=$2 AND role='pentester') THEN (`+coverageSQL+`) END,
 'byStatus',coalesce((SELECT jsonb_object_agg(status,n) FROM (SELECT status,count(*) n FROM visible GROUP BY status) x),'{}'::jsonb),
 'bySeverity',coalesce((SELECT jsonb_object_agg(severity,n) FROM (SELECT severity,count(*) n FROM visible WHERE status<>'false_positive' GROUP BY severity) x),'{}'::jsonb))`, c.Param("projectID"), subject(c)).Scan(&raw)
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, raw)
}
func (s *Server) reportEvidence(c *gin.Context) {
	if !pentester(c) {
		return
	}
	s.list(c, `SELECT jsonb_build_object('id',id,'title',title,'kind',kind,'mime',mime,'createdAt',created_at) FROM evidence WHERE finding_id=$1 ORDER BY created_at,id`, c.Param("findingID"))
}
func validReportIDs(ids []string) bool {
	if len(ids) > 50 {
		return false
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !uuid.MatchString(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}
func (s *Server) exportReport(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input reportInput
	if !bindLimit(c, &input, 16384) {
		return
	}
	if input.AssessmentID != "" && !uuid.MatchString(input.AssessmentID) {
		fail(c, 400, "ID penilaian tidak valid")
		return
	}
	if !input.Reviewed || !validReportIDs(input.FindingIDs) || !validReportIDs(input.EvidenceIDs) {
		fail(c, 400, "Tinjau isi laporan; pilih maksimal 50 temuan dan 50 bukti unik")
		return
	}
	// Empty slices bind as empty PostgreSQL arrays rather than NULL.
	if input.FindingIDs == nil {
		input.FindingIDs = []string{}
	}
	if input.EvidenceIDs == nil {
		input.EvidenceIDs = []string{}
	}
	select {
	case s.reportSlots <- struct{}{}:
		defer func() { <-s.reportSlots }()
	default:
		fail(c, 429, "Dua laporan sedang diproses; coba lagi sebentar")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	tx, err := s.DB.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		dbFail(c, err)
		return
	}
	defer tx.Rollback(context.Background())
	doc, err := loadReport(ctx, tx, c.Param("projectID"), subject(c), input)
	if err != nil {
		switch {
		case errors.Is(err, errReportSelection):
			fail(c, 404, "Pilihan laporan tidak tersedia")
		case errors.Is(err, errReportLimit):
			fail(c, 413, "Laporan terlalu besar; kurangi pilihan temuan atau bukti")
		default:
			dbFail(c, err)
		}
		return
	}
	if err = tx.Commit(ctx); err != nil {
		dbFail(c, err)
		return
	}
	data, err := renderReport(ctx, doc)
	if err != nil {
		fail(c, 413, "PDF tidak dapat dibuat dalam batas ekspor; kurangi pilihan atau panjang isi")
		return
	}
	var allowed bool
	if err = s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM members WHERE project_id=$1 AND subject=$2 AND role='pentester')`, c.Param("projectID"), subject(c)).Scan(&allowed); err != nil {
		dbFail(c, err)
		return
	}
	if !allowed {
		fail(c, 403, "Hak akses laporan telah berubah")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", `attachment; filename="findingtrail-report.pdf"`)
	c.Data(200, "application/pdf", data)
}

func loadReport(ctx context.Context, tx pgx.Tx, project, actor string, input reportInput) (reportDocument, error) {
	doc := reportDocument{Generated: time.Now().UTC()}
	err := tx.QueryRow(ctx, `SELECT p.name,p.description FROM projects p JOIN members m ON m.project_id=p.id WHERE p.id=$1 AND m.subject=$2 AND m.role='pentester'`, project, actor).Scan(&doc.Name, &doc.Description)
	if isMissing(err) {
		return doc, errReportSelection
	}
	if err != nil {
		return doc, err
	}
	// Budgets apply to the complete snapshot, before decoding image data or rendering.
	budget := len(doc.Name) + len(doc.Description)
	readJSON := func(query string, args []any, visit func([]byte) error) error {
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return err
			}
			budget += len(raw)
			if budget > 400000 {
				return errReportLimit
			}
			if err = visit(raw); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	err = readJSON(`SELECT to_jsonb(a) FROM (SELECT id,kind,value,environment,ports,path FROM assets WHERE project_id=$1 ORDER BY kind,value,id LIMIT 501) a`, []any{project}, func(raw []byte) error {
		var a reportScope
		if err := json.Unmarshal(raw, &a); err != nil {
			return err
		}
		doc.Scope = append(doc.Scope, a)
		if len(doc.Scope) > 500 {
			return errReportLimit
		}
		return nil
	})
	if err != nil {
		return doc, err
	}
	indexes := map[string]int{}
	if input.AssessmentID != "" {
		var b assessment
		err := tx.QueryRow(ctx, `SELECT name,created_at,scope,
			(SELECT coalesce(jsonb_object_agg(fid,findings->fid),'{}') FROM unnest($3::text[]) fid WHERE findings ? fid)
			FROM assessments WHERE project_id=$1 AND id=$2`, project, input.AssessmentID, input.FindingIDs).
			Scan(&b.Name, &b.Created, &b.Scope, &b.Findings)
		if isMissing(err) {
			return doc, errReportSelection
		}
		if err != nil {
			return doc, err
		}
		previousJSON, err := json.Marshal(b)
		if err != nil {
			return doc, err
		}
		budget += len(previousJSON)
		if budget > 400000 {
			return doc, errReportLimit
		}
		doc.Baseline = &b
	}
	if err = tx.QueryRow(ctx, coverageSQL, project).Scan(&doc.Coverage); err != nil {
		return doc, err
	}
	err = readJSON(`SELECT `+findingJSON+` FROM findings f WHERE f.project_id=$1 AND f.id=ANY($2::uuid[]) ORDER BY CASE f.severity WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 4 END,f.created_at,f.id`, []any{project, input.FindingIDs}, func(raw []byte) error {
		var f reportFinding
		if err := json.Unmarshal(raw, &f); err != nil {
			return err
		}
		indexes[f.ID] = len(doc.Findings)
		doc.Findings = append(doc.Findings, f)
		return nil
	})
	if err != nil {
		return doc, err
	}
	if len(doc.Findings) != len(input.FindingIDs) {
		return doc, errReportSelection
	}
	var count int
	var imageBytes int64
	err = tx.QueryRow(ctx, `SELECT count(*),coalesce(sum(octet_length(e.image)),0) FROM evidence e JOIN findings f ON f.id=e.finding_id WHERE f.project_id=$1 AND f.id=ANY($2::uuid[]) AND e.id=ANY($3::uuid[])`, project, input.FindingIDs, input.EvidenceIDs).Scan(&count, &imageBytes)
	if err != nil {
		return doc, err
	}
	if count != len(input.EvidenceIDs) {
		return doc, errReportSelection
	}
	if imageBytes > 10<<20 {
		return doc, errReportLimit
	}
	rows, err := tx.Query(ctx, `SELECT jsonb_build_object('id',e.id,'findingID',e.finding_id,'kind',e.kind,'title',e.title,'text',e.text,'mime',e.mime,'createdAt',e.created_at),e.image FROM evidence e JOIN findings f ON f.id=e.finding_id WHERE f.project_id=$1 AND f.id=ANY($2::uuid[]) AND e.id=ANY($3::uuid[]) ORDER BY e.created_at,e.id`, project, input.FindingIDs, input.EvidenceIDs)
	if err != nil {
		return doc, err
	}
	for rows.Next() {
		var raw []byte
		var e reportEvidence
		if err = rows.Scan(&raw, &e.Image); err != nil {
			break
		}
		budget += len(raw)
		if budget > 400000 {
			err = errReportLimit
			break
		}
		if err = json.Unmarshal(raw, &e); err != nil {
			break
		}
		i := indexes[e.FindingID]
		doc.Findings[i].Evidence = append(doc.Findings[i].Evidence, e)
	}
	rowErr := rows.Err()
	rows.Close()
	if err != nil {
		return doc, err
	}
	if rowErr != nil {
		return doc, rowErr
	}
	historyCount := 0
	err = readJSON(`SELECT to_jsonb(h) FROM (
 SELECT v.finding_id AS "findingID",'validation_'||v.decision AS kind,v.actor,v.note,'' AS reference,'' AS criteria,'' AS assignee,'' AS "previousAssignee",'' AS "fromStatus",v.decision AS "toStatus",'' AS "requestID",v.created_at AS "createdAt",0::bigint AS sequence FROM validations v JOIN findings f ON f.id=v.finding_id WHERE f.project_id=$1 AND f.id=ANY($2::uuid[])
 UNION ALL SELECT e.finding_id,e.kind,e.actor,e.note,e.reference_text,e.criteria,e.assignee,e.previous_assignee,e.from_status,e.to_status,coalesce(e.request_id::text,''),e.created_at,e.sequence FROM finding_events e JOIN findings f ON f.id=e.finding_id WHERE f.project_id=$1 AND f.id=ANY($2::uuid[])
 ) h ORDER BY "createdAt",sequence LIMIT 1001`, []any{project, input.FindingIDs}, func(raw []byte) error {
		historyCount++
		if historyCount > 1000 {
			return errReportLimit
		}
		var h reportHistory
		if err := json.Unmarshal(raw, &h); err != nil {
			return err
		}
		i := indexes[h.FindingID]
		doc.Findings[i].History = append(doc.Findings[i].History, h)
		return nil
	})
	return doc, err
}
