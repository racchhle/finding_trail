package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var certificateHTTP = &http.Client{Timeout: 35 * time.Second}

func (s *Server) syncCertificates(c *gin.Context) {
	kind, ok := s.mapAsset(c)
	if !ok {
		return
	}
	if kind != "domain" && kind != "subdomain" {
		fail(c, 400, "Pilih domain dalam scope")
		return
	}
	ctx := c.Request.Context()
	project := c.Param("projectID")
	var root, env string
	if err := s.DB.QueryRow(ctx, "SELECT value,environment FROM assets WHERE project_id=$1 AND id=$2", project, c.Param("assetID")).Scan(&root, &env); err != nil {
		dbFail(c, err)
		return
	}
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(40 * time.Second))
	total, added, status, err := s.collectCertificates(ctx, project, env, root)
	if err != nil {
		fail(c, status, err.Error())
		return
	}
	c.JSON(200, gin.H{"total": total, "added": added})
}

func (s *Server) collectCertificates(ctx context.Context, project, env, root string) (int, int, int, error) {
	params := url.Values{"q": {"%." + root}, "output": {"json"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://crt.sh/?"+params.Encode(), nil)
	if err != nil {
		return 0, 0, 400, errors.New("Domain tidak valid")
	}
	resp, err := certificateHTTP.Do(req)
	if err != nil {
		return 0, 0, 502, errors.New("crt.sh belum merespons. Coba lagi nanti.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, 0, 502, fmt.Errorf("crt.sh mengembalikan HTTP %d. Coba lagi nanti.", resp.StatusCode)
	}
	const maxBytes = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(raw) > maxBytes {
		return 0, 0, 502, errors.New("Respons crt.sh tidak lengkap atau melebihi 8 MiB.")
	}
	var rows []struct {
		Names string `json:"name_value"`
	}
	if json.Unmarshal(raw, &rows) != nil || rows == nil {
		return 0, 0, 502, errors.New("Respons sertifikat dari crt.sh tidak valid.")
	}
	seen := map[string]bool{}
	names := []string{}
	for _, row := range rows {
		for _, entry := range strings.Fields(row.Names) {
			host, err := NormalizeAsset("subdomain", entry)
			if err == nil && strings.HasSuffix(host, "."+root) && !seen[host] {
				names = append(names, host)
				seen[host] = true
			}
		}
	}
	var added int
	err = s.DB.QueryRow(ctx, `WITH saved AS (
		INSERT INTO certificate_hosts(project_id,environment,hostname)
		SELECT $1::uuid,$2::text,name FROM unnest($3::text[]) name ORDER BY name
		ON CONFLICT(project_id,environment,hostname) DO UPDATE SET
		last_seen=greatest(certificate_hosts.last_seen,excluded.last_seen),sightings=certificate_hosts.sightings+1
		RETURNING sightings)
		SELECT count(*) FILTER(WHERE sightings=1) FROM saved`, project, env, names).Scan(&added)
	if err != nil {
		return 0, 0, 500, errors.New("Hasil crt.sh gagal disimpan")
	}
	return len(names), added, 200, nil
}
