package workspace

import (
	"strings"
	"unicode/utf8"

	"finding_trail/api/internal/auth"
	"github.com/gin-gonic/gin"
)

func (s *Server) reviewInventoryOwnership(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Hostname    string
		Environment string
		Status      string
		Note        string
		Version     *int32
	}
	if !bindLimit(c, &input, 12<<10) {
		return
	}
	hostname, err := NormalizeAsset("subdomain", input.Hostname)
	environment, note := strings.TrimSpace(input.Environment), strings.TrimSpace(input.Note)
	if err != nil || environment == "" || len(environment) > 80 || input.Version == nil ||
		*input.Version < 0 || *input.Version == 2147483647 ||
		strings.ContainsRune(environment, 0) || strings.ContainsRune(note, 0) ||
		note == "" || utf8.RuneCountInString(note) > 1000 {
		fail(c, 400, "Hostname, environment, versi, atau alasan peninjauan tidak valid")
		return
	}
	switch input.Status {
	case "confirmed", "excluded":
	case "pending":
		if *input.Version == 0 {
			fail(c, 400, "Hanya keputusan yang sudah disimpan yang bisa dibuka kembali")
			return
		}
	default:
		fail(c, 400, "Status kepemilikan tidak valid")
		return
	}

	user := c.MustGet("user").(auth.User)
	reviewer := user.Username
	if reviewer == "" {
		reviewer = user.Subject
	}
	var eligible, saved bool
	err = s.DB.QueryRow(c.Request.Context(), `
		WITH previous AS (
			SELECT coalesce(max(version),0) AS version FROM inventory_ownership_reviews
			WHERE project_id=$1 AND environment=$2 AND hostname=$3
		), eligible AS (
			SELECT version FROM previous WHERE version > 0 OR (
				EXISTS (SELECT 1 FROM passive_subdomains WHERE project_id=$1 AND environment=$2 AND hostname=$3)
				AND NOT EXISTS (SELECT 1 FROM assets WHERE project_id=$1 AND environment=$2 AND value=$3)
			)
		), inserted AS (
			INSERT INTO inventory_ownership_reviews(project_id,environment,hostname,version,status,note,actor,reviewer)
			SELECT $1,$2,$3,version+1,$5,$6,$7,$8 FROM eligible WHERE version=$4
			ON CONFLICT DO NOTHING RETURNING 1
		)
		SELECT EXISTS(SELECT 1 FROM eligible), EXISTS(SELECT 1 FROM inserted)`,
		c.Param("projectID"), environment, hostname, *input.Version, input.Status, note, user.Subject, reviewer,
	).Scan(&eligible, &saved)
	if err != nil {
		dbFail(c, err)
		return
	}
	if !eligible {
		fail(c, 404, "Kandidat aset discovery tidak ditemukan")
		return
	}
	if !saved {
		fail(c, 409, "Keputusan telah berubah. Muat ulang keputusan terbaru lalu coba lagi.")
		return
	}
	c.JSON(201, gin.H{"status": input.Status, "version": *input.Version + 1})
}
