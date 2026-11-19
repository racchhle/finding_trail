package workspace

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// The same paginated list serves the linked items and the pentester's picker.
func (s *Server) findingLinks(c *gin.Context) {
	available := c.Query("available") == "true"
	if available && !pentester(c) {
		return
	}
	project, finding := c.Param("projectID"), c.Param("findingID")
	switch c.Param("kind") {
	case "assets":
		s.list(c, `SELECT jsonb_build_object('id',a.id,'label',a.value || ' (' || a.environment || ')','primary',a.id=f.asset_id)
			FROM findings f JOIN assets a ON a.project_id=f.project_id
			WHERE f.project_id=$1 AND f.id=$2 AND $3 <> EXISTS
			(SELECT 1 FROM finding_affected_assets l WHERE l.finding_id=f.id AND l.asset_id=a.id)
			ORDER BY (a.id=f.asset_id) DESC,a.value,a.environment,a.id`, project, finding, available)
	case "findings":
		s.list(c, `SELECT jsonb_build_object('id',f.id,'label',f.title)
			FROM findings f WHERE f.project_id=$1 AND f.id<>$2::uuid
			AND ($4='pentester' OR (f.assigned_to=$5 AND f.status<>'draft'))
			AND $3 <> EXISTS (SELECT 1 FROM related_findings l
			WHERE l.first_id=least(f.id,$2::uuid) AND l.second_id=greatest(f.id,$2::uuid))
			ORDER BY f.title,f.id`, project, finding, available, c.GetString("role"), subject(c))
	default:
		fail(c, 404, "Jenis relasi tidak ditemukan")
	}
}

func (s *Server) changeFindingLink(c *gin.Context) {
	if !pentester(c) {
		return
	}
	project, finding, target := c.Param("projectID"), c.Param("findingID"), c.Param("target")
	if !uuid.MatchString(target) {
		fail(c, 400, "ID tujuan tidak valid")
		return
	}
	remove := c.Request.Method == http.MethodDelete
	var query string
	switch c.Param("kind") {
	case "assets":
		if remove {
			query = `DELETE FROM finding_extra_assets WHERE project_id=$1 AND finding_id=$2 AND asset_id=$3`
		} else {
			query = `WITH source AS (SELECT id,asset_id FROM findings WHERE project_id=$1 AND id=$2 FOR UPDATE)
				INSERT INTO finding_extra_assets SELECT $1,source.id,a.id FROM source JOIN assets a ON a.id<>source.asset_id
				WHERE a.project_id=$1 AND a.id=$3 ON CONFLICT DO NOTHING`
		}
	case "findings":
		if remove {
			query = `DELETE FROM related_findings WHERE project_id=$1
				AND first_id=least($2::uuid,$3::uuid) AND second_id=greatest($2::uuid,$3::uuid)`
		} else {
			query = `INSERT INTO related_findings SELECT project_id,least(id,$2::uuid),greatest(id,$2::uuid)
				FROM findings WHERE project_id=$1 AND id=$3 AND id<>$2 ON CONFLICT DO NOTHING`
		}
	default:
		fail(c, 404, "Jenis relasi tidak ditemukan")
		return
	}
	result, err := s.DB.Exec(c.Request.Context(), query, project, finding, target)
	if err != nil {
		dbFail(c, err)
		return
	}
	if result.RowsAffected() == 0 && !remove {
		fail(c, 409, "Tujuan tidak tersedia atau sudah tertaut")
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": target})
}
