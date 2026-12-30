package workspace

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func isMissing(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
func (s *Server) projects(c *gin.Context) {
	s.list(c, `SELECT jsonb_build_object('id',p.id,'name',p.name,'description',p.description,'role',m.role) FROM projects p JOIN members m ON m.project_id=p.id WHERE m.subject=$1 ORDER BY p.created_at DESC,p.id`, subject(c))
}
func (s *Server) createProject(c *gin.Context) {
	var input struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !bind(c, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 120 || len(input.Description) > 4000 {
		fail(c, 400, "Nama project wajib diisi, maksimal 120 karakter")
		return
	}
	tx, err := s.DB.Begin(c.Request.Context())
	if err != nil {
		dbFail(c, err)
		return
	}
	defer tx.Rollback(c.Request.Context())
	var id string
	if err = tx.QueryRow(c.Request.Context(), "INSERT INTO projects(name,description) VALUES($1,$2) RETURNING id::text", Redact(input.Name), Redact(input.Description)).Scan(&id); err == nil {
		_, err = tx.Exec(c.Request.Context(), "INSERT INTO members(project_id,subject,role) VALUES($1,$2,'pentester')", id, subject(c))
	}
	if err == nil {
		err = tx.Commit(c.Request.Context())
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(201, gin.H{"id": id})
}
func (s *Server) project(c *gin.Context) {
	var name, description string
	err := s.DB.QueryRow(c.Request.Context(), "SELECT name,description FROM projects WHERE id=$1", c.Param("projectID")).Scan(&name, &description)
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, gin.H{"id": c.Param("projectID"), "name": name, "description": description, "role": c.GetString("role")})
}
func (s *Server) members(c *gin.Context) {
	s.list(c, `SELECT jsonb_build_object('subject',subject,'role',role) FROM members WHERE project_id=$1 ORDER BY role,subject`, c.Param("projectID"))
}
func (s *Server) saveMember(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Subject string `json:"subject"`
		Role    string `json:"role"`
	}
	if !bind(c, &input) {
		return
	}
	if !uuid.MatchString(input.Subject) || (input.Role != "pentester" && input.Role != "developer") {
		fail(c, 400, "Subject Keycloak UUID dan peran yang valid wajib diisi")
		return
	}
	tx, err := s.DB.Begin(c.Request.Context())
	if err != nil {
		dbFail(c, err)
		return
	}
	defer tx.Rollback(c.Request.Context())
	var locked string
	if err = tx.QueryRow(c.Request.Context(), "SELECT id::text FROM projects WHERE id=$1 FOR UPDATE", c.Param("projectID")).Scan(&locked); err != nil {
		dbFail(c, err)
		return
	}
	// Recheck permissions under the lock in case another pentester changed this membership.
	var callerRole string
	if err = tx.QueryRow(c.Request.Context(), "SELECT role FROM members WHERE project_id=$1 AND subject=$2", locked, subject(c)).Scan(&callerRole); err != nil {
		dbFail(c, err)
		return
	}
	if callerRole != "pentester" {
		fail(c, 403, "Keanggotaan telah berubah")
		return
	}
	var last bool
	if err = tx.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM members WHERE project_id=$1 AND subject=$2 AND role='pentester') AND (SELECT count(*) FROM members WHERE project_id=$1 AND role='pentester')=1`, locked, input.Subject).Scan(&last); err != nil {
		dbFail(c, err)
		return
	}
	if last && input.Role != "pentester" {
		fail(c, 409, "Project harus memiliki minimal satu pentester")
		return
	}
	_, err = tx.Exec(c.Request.Context(), "INSERT INTO members(project_id,subject,role) VALUES($1,$2,$3) ON CONFLICT(project_id,subject) DO UPDATE SET role=excluded.role", locked, input.Subject, input.Role)
	if err == nil {
		err = tx.Commit(c.Request.Context())
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(201, gin.H{"subject": input.Subject, "role": input.Role})
}
func (s *Server) assets(c *gin.Context) {
	s.list(c, `SELECT jsonb_build_object('id',id,'kind',kind,'value',value,'environment',environment,'ports',ports,'path',path) FROM assets WHERE project_id=$1 ORDER BY kind,value,id`, c.Param("projectID"))
}

func (s *Server) deleteAsset(c *gin.Context) {
	tx, ok := s.lockPentesterProject(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	defer tx.Rollback(ctx)
	id := c.Param("assetID")
	if !uuid.MatchString(id) {
		fail(c, 404, "Aset tidak ditemukan")
		return
	}
	result, err := tx.Exec(ctx, "DELETE FROM assets WHERE project_id=$1 AND id=$2", c.Param("projectID"), id)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		fail(c, 409, "Aset masih digunakan oleh data proyek dan belum dapat dihapus.")
		return
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	if result.RowsAffected() == 0 {
		fail(c, 404, "Aset tidak ditemukan")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, gin.H{"id": id})
}
func (s *Server) createAsset(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Kind        string `json:"kind"`
		Value       string `json:"value"`
		Environment string `json:"environment"`
		Ports       string `json:"ports"`
		Path        string `json:"path"`
	}
	if !bind(c, &input) {
		return
	}
	value, err := NormalizeAsset(input.Kind, input.Value)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	input.Environment = strings.TrimSpace(input.Environment)
	if input.Environment == "" || len(input.Environment) > 80 || len(input.Ports) > 200 || !ValidPorts(input.Ports) || len(input.Path) > 1000 || (input.Path != "" && !strings.HasPrefix(input.Path, "/")) || strings.ContainsAny(input.Path, "?#\r\n") {
		fail(c, 400, "Environment, port, atau batas path tidak valid")
		return
	}
	var id string
	err = s.DB.QueryRow(c.Request.Context(), "INSERT INTO assets(project_id,kind,value,environment,ports,path) VALUES($1,$2,$3,$4,$5,$6) RETURNING id::text", c.Param("projectID"), input.Kind, value, Redact(input.Environment), input.Ports, input.Path).Scan(&id)
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(201, gin.H{"id": id})
}
