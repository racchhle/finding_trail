package workspace

import (
	"encoding/json"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type workflowTransaction struct {
	tx      pgx.Tx
	finding Finding
}
type workflowEvent struct{ Kind, Note, Reference, Criteria, PreviousAssignee, RequestID, RemediationID string }

func developer(c *gin.Context) bool {
	if c.GetString("role") != "developer" {
		fail(c, 403, "Tindakan ini memerlukan developer yang ditugaskan")
		return false
	}
	return true
}
func workflowText(value string, max int, required bool) (string, bool) {
	value = strings.TrimSpace(value)
	if strings.ContainsRune(value, 0) || len(value) > max {
		return "", false
	}
	value = Redact(value)
	return value, len(value) <= max && (!required || value != "")
}
func (s *Server) lockWorkflow(c *gin.Context, expected *int, requiredRole string) (*workflowTransaction, bool) {
	if expected == nil || *expected < 0 {
		fail(c, 400, "Versi temuan wajib disertakan; muat ulang detail terlebih dahulu")
		return nil, false
	}
	ctx := c.Request.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		dbFail(c, err)
		return nil, false
	}
	ready := false
	defer func() {
		if !ready {
			tx.Rollback(ctx)
		}
	}()
	if _, err = tx.Exec(ctx, "SET LOCAL lock_timeout='5s'"); err != nil {
		dbFail(c, err)
		return nil, false
	}
	var project string
	if err = tx.QueryRow(ctx, "SELECT id::text FROM projects WHERE id=$1 FOR UPDATE", c.Param("projectID")).Scan(&project); err != nil {
		if isMissing(err) {
			fail(c, 404, "Project tidak ditemukan")
		} else {
			dbFail(c, err)
		}
		return nil, false
	}
	var role string
	if err = tx.QueryRow(ctx, "SELECT role FROM members WHERE project_id=$1 AND subject=$2", project, subject(c)).Scan(&role); err != nil {
		if isMissing(err) {
			fail(c, 404, "Project tidak ditemukan")
		} else {
			dbFail(c, err)
		}
		return nil, false
	}
	if role != requiredRole {
		fail(c, 403, "Peran telah berubah; tindakan ini tidak diizinkan")
		return nil, false
	}
	var raw []byte
	if err = tx.QueryRow(ctx, `SELECT `+findingJSON+` FROM findings f WHERE f.id=$1 AND f.project_id=$2 FOR UPDATE`, c.Param("findingID"), project).Scan(&raw); err != nil {
		if isMissing(err) {
			fail(c, 404, "Temuan tidak ditemukan")
		} else {
			dbFail(c, err)
		}
		return nil, false
	}
	var finding Finding
	if err = json.Unmarshal(raw, &finding); err != nil {
		dbFail(c, err)
		return nil, false
	}
	if role == "developer" && (finding.AssignedTo != subject(c) || finding.Status == "draft") {
		fail(c, 404, "Temuan tidak ditemukan")
		return nil, false
	}
	if finding.WorkflowVersion != *expected {
		fail(c, 409, "Temuan telah berubah. Muat ulang detail sebelum melanjutkan")
		return nil, false
	}
	ready = true
	return &workflowTransaction{tx: tx, finding: finding}, true
}
func (w *workflowTransaction) finish(c *gin.Context, event workflowEvent, nextStatus string) {
	f := w.finding
	ctx := c.Request.Context()
	var id string
	err := w.tx.QueryRow(ctx, `INSERT INTO finding_events(finding_id,kind,actor,from_status,to_status,note,reference_text,criteria,assignee,previous_assignee,request_id,remediation_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,'')::uuid,NULLIF($12,'')::uuid) RETURNING id::text`, f.ID, event.Kind, subject(c), f.Status, nextStatus, event.Note, event.Reference, event.Criteria, f.AssignedTo, event.PreviousAssignee, event.RequestID, event.RemediationID).Scan(&id)
	if err != nil {
		dbFail(c, err)
		return
	}
	active := f.ActiveRetestID
	if event.Kind == "retest_requested" {
		active = id
	}
	if event.Kind == "retest_failed" || event.Kind == "retest_passed" {
		active = ""
	}
	_, err = w.tx.Exec(ctx, `UPDATE findings SET status=$1,assigned_to=NULLIF($2,''),retest_criteria=$3,workflow_version=workflow_version+1,active_retest_id=NULLIF($4,'')::uuid,closed_at=CASE WHEN $1='closed' THEN now() ELSE NULL END,updated_at=now() WHERE id=$5`, nextStatus, f.AssignedTo, f.RetestCriteria, active, f.ID)
	if err == nil {
		err = w.tx.Commit(ctx)
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(201, gin.H{"id": id, "findingId": f.ID, "status": nextStatus, "workflowVersion": f.WorkflowVersion + 1, "activeRetestId": active})
}
func actionable(status string) bool { return status == "confirmed" || status == "in_progress" }
func (s *Server) assignFinding(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Expected   *int   `json:"expectedVersion"`
		AssignedTo string `json:"assignedTo"`
		Note       string `json:"note"`
	}
	if !bind(c, &input) {
		return
	}
	note, ok := workflowText(input.Note, 4000, false)
	if !ok || !uuid.MatchString(input.AssignedTo) {
		fail(c, 400, "Developer dan catatan penugasan tidak valid")
		return
	}
	w, ok := s.lockWorkflow(c, input.Expected, "pentester")
	if !ok {
		return
	}
	defer w.tx.Rollback(c.Request.Context())
	if !actionable(w.finding.Status) {
		fail(c, 409, "Penugasan hanya dapat diubah pada temuan terkonfirmasi atau dalam perbaikan")
		return
	}
	if w.finding.AssignedTo == input.AssignedTo {
		fail(c, 409, "Developer tersebut sudah ditugaskan")
		return
	}
	var valid bool
	if err := w.tx.QueryRow(c.Request.Context(), "SELECT EXISTS(SELECT 1 FROM members WHERE project_id=$1 AND subject=$2 AND role='developer')", c.Param("projectID"), input.AssignedTo).Scan(&valid); err != nil {
		dbFail(c, err)
		return
	}
	if !valid {
		fail(c, 400, "Penanggung jawab harus developer project ini")
		return
	}
	previous := w.finding.AssignedTo
	w.finding.AssignedTo = input.AssignedTo
	w.finish(c, workflowEvent{Kind: "assignment", Note: note, PreviousAssignee: previous}, w.finding.Status)
}
func (s *Server) setRetestCriteria(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Expected *int   `json:"expectedVersion"`
		Criteria string `json:"criteria"`
	}
	if !bind(c, &input) {
		return
	}
	criteria, ok := workflowText(input.Criteria, 8000, true)
	if !ok {
		fail(c, 400, "Kriteria retest wajib diisi, maksimal 8000 byte")
		return
	}
	w, ok := s.lockWorkflow(c, input.Expected, "pentester")
	if !ok {
		return
	}
	defer w.tx.Rollback(c.Request.Context())
	if !actionable(w.finding.Status) {
		fail(c, 409, "Kriteria tidak dapat diubah saat retest berjalan atau temuan ditutup")
		return
	}
	if w.finding.RetestCriteria == criteria {
		fail(c, 409, "Kriteria tersebut sudah tersimpan")
		return
	}
	w.finding.RetestCriteria = criteria
	w.finish(c, workflowEvent{Kind: "criteria", Criteria: criteria}, w.finding.Status)
}
func (s *Server) addRemediation(c *gin.Context) {
	if !developer(c) {
		return
	}
	var input struct {
		Expected  *int   `json:"expectedVersion"`
		Note      string `json:"note"`
		Reference string `json:"reference"`
	}
	if !bind(c, &input) {
		return
	}
	note, ok := workflowText(input.Note, 16000, true)
	reference, refOK := workflowText(input.Reference, 2000, false)
	if !ok || !refOK {
		fail(c, 400, "Catatan perbaikan wajib, maksimal 16000 byte; referensi maksimal 2000 byte")
		return
	}
	w, ok := s.lockWorkflow(c, input.Expected, "developer")
	if !ok {
		return
	}
	defer w.tx.Rollback(c.Request.Context())
	if !actionable(w.finding.Status) {
		fail(c, 409, "Catatan perbaikan hanya dapat ditambahkan sebelum permintaan retest")
		return
	}
	w.finish(c, workflowEvent{Kind: "remediation", Note: note, Reference: reference}, "in_progress")
}
func (s *Server) requestRetest(c *gin.Context) {
	if !developer(c) {
		return
	}
	var input struct {
		Expected *int   `json:"expectedVersion"`
		Note     string `json:"note"`
		Accepted bool   `json:"criteriaAccepted"`
	}
	if !bind(c, &input) {
		return
	}
	note, ok := workflowText(input.Note, 4000, true)
	if !ok || !input.Accepted {
		fail(c, 400, "Catatan permintaan dan persetujuan kriteria retest wajib diisi")
		return
	}
	w, ok := s.lockWorkflow(c, input.Expected, "developer")
	if !ok {
		return
	}
	defer w.tx.Rollback(c.Request.Context())
	if w.finding.Status != "in_progress" || strings.TrimSpace(w.finding.RetestCriteria) == "" {
		fail(c, 409, "Mulai perbaikan dan minta pentester menetapkan kriteria retest terlebih dahulu")
		return
	}
	var remediation string
	err := w.tx.QueryRow(c.Request.Context(), `SELECT id::text FROM finding_events WHERE finding_id=$1 AND kind='remediation' AND actor=$2 AND sequence>COALESCE((SELECT max(sequence) FROM finding_events WHERE finding_id=$1 AND kind IN ('retest_failed','assignment')),0) ORDER BY sequence DESC LIMIT 1`, w.finding.ID, subject(c)).Scan(&remediation)
	if err != nil {
		if isMissing(err) {
			fail(c, 409, "Catat perbaikan baru setelah retest gagal atau perubahan penugasan sebelum meminta retest lagi")
		} else {
			dbFail(c, err)
		}
		return
	}
	w.finish(c, workflowEvent{Kind: "retest_requested", Note: note, Criteria: w.finding.RetestCriteria, RemediationID: remediation}, "ready_for_retest")
}
func (s *Server) recordRetest(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Expected  *int   `json:"expectedVersion"`
		RequestID string `json:"requestId"`
		Outcome   string `json:"outcome"`
		Note      string `json:"note"`
	}
	if !bind(c, &input) {
		return
	}
	note, ok := workflowText(input.Note, 16000, true)
	if !ok || !uuid.MatchString(input.RequestID) || (input.Outcome != "passed" && input.Outcome != "failed") {
		fail(c, 400, "Permintaan, hasil lulus/gagal, dan observasi retest wajib diisi")
		return
	}
	w, ok := s.lockWorkflow(c, input.Expected, "pentester")
	if !ok {
		return
	}
	defer w.tx.Rollback(c.Request.Context())
	if w.finding.Status != "ready_for_retest" || w.finding.ActiveRetestID != input.RequestID {
		fail(c, 409, "Permintaan retest sudah berubah atau sudah dinilai")
		return
	}
	var criteria string
	if err := w.tx.QueryRow(c.Request.Context(), "SELECT criteria FROM finding_events WHERE id=$1 AND finding_id=$2 AND kind='retest_requested'", input.RequestID, w.finding.ID).Scan(&criteria); err != nil {
		dbFail(c, err)
		return
	}
	status := "in_progress"
	if input.Outcome == "passed" {
		status = "closed"
	}
	w.finish(c, workflowEvent{Kind: "retest_" + input.Outcome, Note: note, Criteria: criteria, RequestID: input.RequestID}, status)
}
func (s *Server) findingActivity(c *gin.Context) {
	s.list(c, `SELECT jsonb_build_object('id',id,'kind',kind,'actor',actor,'fromStatus',from_status,'toStatus',to_status,'note',note,'reference',reference_text,'criteria',criteria,'assignedTo',assignee,'previousAssignedTo',previous_assignee,'requestId',coalesce(request_id::text,''),'remediationId',coalesce(remediation_id::text,''),'createdAt',created_at) FROM finding_events WHERE finding_id=$1 ORDER BY sequence DESC`, c.Param("findingID"))
}
