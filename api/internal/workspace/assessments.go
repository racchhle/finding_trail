package workspace

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type assessmentFinding struct {
	Status, Severity string
	Passed, Failed   int
}
type assessment struct {
	Name     string
	Created  time.Time
	Scope    []reportScope
	Findings map[string]assessmentFinding
}

func (s *Server) assessments(c *gin.Context) {
	if pentester(c) {
		s.list(c, `SELECT jsonb_build_object('id',id,'name',name,'createdAt',created_at)
			FROM assessments WHERE project_id=$1 ORDER BY created_at DESC,id`, c.Param("projectID"))
	}
}

func (s *Server) saveAssessment(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct{ Name string }
	if !bindLimit(c, &input, 2048) {
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 100 {
		fail(c, 400, "Nama penilaian harus berisi 1 sampai 100 karakter")
		return
	}
	var id string
	err := s.DB.QueryRow(c.Request.Context(), `WITH scope AS (
		SELECT id,kind,value,environment,ports,path FROM assets WHERE project_id=$1 ORDER BY kind,value,id LIMIT 501
	), states AS (
		SELECT f.id,f.status,f.severity,
			count(e.id) FILTER (WHERE e.kind='retest_passed') AS passed,
			count(e.id) FILTER (WHERE e.kind='retest_failed') AS failed
		FROM findings f LEFT JOIN finding_events e ON e.finding_id=f.id AND e.kind IN ('retest_passed','retest_failed')
		WHERE f.project_id=$1 GROUP BY f.id
	)
	INSERT INTO assessments(project_id,name,scope,findings)
	SELECT $1,$2,(SELECT coalesce(jsonb_agg(to_jsonb(scope) ORDER BY kind,value,id),'[]') FROM scope),
	(SELECT coalesce(jsonb_object_agg(id,to_jsonb(states)-'id'),'{}') FROM states)
	WHERE (SELECT count(*) FROM scope)<=500 AND EXISTS(SELECT 1 FROM members WHERE project_id=$1 AND subject=$3 AND role='pentester')
	RETURNING id`, c.Param("projectID"), name, subject(c)).Scan(&id)
	if isMissing(err) {
		fail(c, 409, "Periksa hak akses dan batas laporan 500 aset")
		return
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(201, gin.H{"id": id})
}
