package workspace

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var chaosHTTP = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (s *Server) syncChaos(c *gin.Context) {
	kind, ok := s.mapAsset(c)
	if !ok {
		return
	}
	if kind != "domain" && kind != "subdomain" {
		fail(c, 400, "Chaos memerlukan domain dalam scope")
		return
	}
	key := strings.TrimSpace(os.Getenv("PDCP_API_KEY"))
	if key == "" {
		fail(c, 503, "Isi PDCP_API_KEY di .env lalu jalankan docker compose up -d api")
		return
	}
	ctx := c.Request.Context()
	project, asset := c.Param("projectID"), c.Param("assetID")
	var root, env string
	if err := s.DB.QueryRow(ctx, "SELECT value,environment FROM assets WHERE project_id=$1 AND id=$2", project, asset).Scan(&root, &env); err != nil {
		dbFail(c, err)
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://dns.projectdiscovery.io/dns/"+root+"/subdomains", nil)
	if err != nil {
		fail(c, 400, "Domain tidak valid")
		return
	}
	req.Header.Set("Authorization", key)
	resp, err := chaosHTTP.Do(req)
	if err != nil {
		fail(c, 502, "Chaos tidak dapat dihubungi. Coba kembali.")
		return
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 401:
		fail(c, 502, "Chaos menolak API key (HTTP 401). Periksa PDCP_API_KEY di .env lalu jalankan docker compose up -d --no-deps api.")
		return
	case 403:
		fail(c, 502, "Chaos menolak akses (HTTP 403). Periksa izin akun ProjectDiscovery untuk layanan Chaos.")
		return
	case 429:
		fail(c, 429, "Batas permintaan Chaos tercapai. Coba lagi nanti.")
		return
	default:
		fail(c, 502, fmt.Sprintf("Permintaan ke Chaos gagal (HTTP %d).", resp.StatusCode))
		return
	}
	const limit = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) > limit {
		fail(c, 502, "Respons Chaos tidak lengkap atau terlalu besar")
		return
	}
	var data struct {
		Domain     string
		Subdomains []string
	}
	if json.Unmarshal(raw, &data) != nil || !strings.EqualFold(root, data.Domain) || data.Subdomains == nil {
		fail(c, 502, "Respons subdomain Chaos tidak valid")
		return
	}
	names := []string{}
	for _, prefix := range data.Subdomains {
		host, err := NormalizeAsset("subdomain", prefix+"."+root)
		if err == nil {
			names = append(names, host)
		}
	}
	var total, added int
	err = s.DB.QueryRow(ctx, `WITH saved AS (
		INSERT INTO chaos_hosts(project_id,environment,hostname)
		SELECT DISTINCT $1::uuid,$2::text,name FROM unnest($3::text[]) name ORDER BY name
		ON CONFLICT(project_id,environment,hostname) DO UPDATE SET
			last_seen=greatest(chaos_hosts.last_seen,excluded.last_seen), sightings=chaos_hosts.sightings+1
		RETURNING sightings)
		SELECT count(*),count(*) FILTER (WHERE sightings=1) FROM saved`, project, env, names).Scan(&total, &added)
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, gin.H{"total": total, "added": added})
}
