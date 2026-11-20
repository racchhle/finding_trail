package workspace

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var subfinderSlots = make(chan struct{}, 2)
var subfinderBinary = "/usr/local/bin/subfinder"

func (s *Server) syncSubfinder(c *gin.Context) {
	kind, ok := s.mapAsset(c)
	if !ok {
		return
	}
	if kind != "domain" && kind != "subdomain" {
		fail(c, 400, "Pilih domain dalam scope")
		return
	}
	project := c.Param("projectID")
	ctx := c.Request.Context()
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(80 * time.Second))
	var root, env string
	if err := s.DB.QueryRow(ctx, "SELECT value,environment FROM assets WHERE project_id=$1 AND id=$2", project, c.Param("assetID")).Scan(&root, &env); err != nil {
		dbFail(c, err)
		return
	}
	total, added, status, err := s.collectSubfinder(ctx, project, env, root)
	if err != nil {
		fail(c, status, err.Error())
		return
	}
	c.JSON(200, gin.H{"total": total, "added": added})
}

func (s *Server) collectSubfinder(parent context.Context, project, env, root string) (int, int, int, error) {
	select {
	case subfinderSlots <- struct{}{}:
		defer func() { <-subfinderSlots }()
	default:
		return 0, 0, 429, errors.New("Subfinder sedang digunakan. Coba kembali.")
	}
	ctx, cancel := context.WithTimeout(parent, 75*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "findingtrail-subfinder-")
	if err != nil {
		return 0, 0, 500, errors.New("Direktori sementara Subfinder tidak tersedia")
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(ctx, subfinderBinary, "-d", root, "-es", "crtsh", "-oJ", "-cs", "-silent", "-duc", "-timeout", "8", "-max-time", "1", "-rl", "5")
	cmd.Env = []string{"HOME=" + dir, "XDG_CONFIG_HOME=" + dir}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return 0, 0, 500, errors.New("Output Subfinder tidak tersedia")
	}
	if err := cmd.Start(); err != nil {
		return 0, 0, 503, errors.New("Subfinder tidak dapat dimulai")
	}
	const limit = 8 << 20
	raw, readErr := io.ReadAll(io.LimitReader(out, limit+1))
	if readErr != nil || len(raw) > limit {
		cancel()
	}
	if err := cmd.Wait(); err != nil || readErr != nil || len(raw) > limit {
		return 0, 0, 502, errors.New("Pencarian Subfinder tidak selesai. Coba kembali.")
	}
	hosts, providers, err := subfinderRows(raw, root)
	if err != nil {
		return 0, 0, 502, errors.New("Hasil Subfinder tidak dapat dibaca")
	}
	var total, added int
	err = s.DB.QueryRow(ctx, `WITH saved AS (
	 INSERT INTO subfinder_hosts(project_id,environment,hostname,provider)
	 SELECT DISTINCT $1::uuid,$2::text,h,p FROM unnest($3::text[],$4::text[]) t(h,p) ORDER BY h,p
	 ON CONFLICT(project_id,environment,hostname,provider) DO UPDATE SET last_seen=greatest(subfinder_hosts.last_seen,excluded.last_seen)
	 RETURNING hostname,first_seen,last_seen)
	 SELECT count(DISTINCT hostname),count(DISTINCT hostname) FILTER (WHERE first_seen=last_seen) FROM saved`, project, env, hosts, providers).Scan(&total, &added)
	if err != nil {
		return 0, 0, 500, errors.New("Hasil Subfinder gagal disimpan")
	}
	return total, added, 200, nil
}

func subfinderRows(raw []byte, root string) ([]string, []string, error) {
	var hosts, providers []string
	lines := bufio.NewScanner(bytes.NewReader(raw))
	for lines.Scan() {
		var row struct {
			Host    string
			Sources []string
			Source  string
		}
		if err := json.Unmarshal(lines.Bytes(), &row); err != nil {
			return nil, nil, err
		}
		if row.Host == "" {
			return nil, nil, errors.New("missing hostname")
		}
		host, err := NormalizeAsset("subdomain", row.Host)
		if err != nil || !strings.HasSuffix(host, "."+root) {
			continue
		}
		if len(row.Sources) == 0 {
			row.Sources = []string{row.Source}
		}
		for _, provider := range row.Sources {
			if provider == "" {
				provider = "unknown"
			}
			hosts = append(hosts, host)
			providers = append(providers, provider)
		}
	}
	return hosts, providers, lines.Err()
}
