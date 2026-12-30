package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

var httpxSlots = make(chan struct{}, 2)

func inspectService(ctx context.Context, target ScanTarget, cfg ScanConfig) (observedService, serviceMetadata, time.Time, error) {
	var service observedService
	var meta serviceMetadata
	var seen time.Time
	var used atomic.Bool
	state := &scanRunState{authorize: func(context.Context) error {
		if !used.CompareAndSwap(false, true) {
			return errors.New("Permintaan layanan sudah dikirim")
		}
		return nil
	}}
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	gateway, err := newScanGateway(ctx, target, cfg.Allow, cfg.DenyHosts, ticker, state)
	if err != nil {
		return service, meta, seen, err
	}
	defer gateway.Close()
	targetURL, err := url.Parse(target.URL)
	if err != nil {
		return service, meta, seen, err
	}
	result, err := readHTTPX(ctx, gateway.URL+targetURL.EscapedPath())
	if state.blocked.Load() {
		return service, meta, seen, errors.New("Koneksi dibatasi oleh kebijakan jaringan proyek")
	}
	if state.limited.Load() {
		return service, meta, seen, errors.New("Respons layanan melebihi batas pemeriksaan")
	}
	if state.failed.Load() {
		return service, meta, seen, errors.New("Gagal menerima respons lengkap dari layanan pada port yang dipilih")
	}
	if err != nil {
		return service, meta, seen, err
	}
	state.baseResponses.Range(func(k, v any) bool {
		service = k.(observedService)
		meta = v.(serviceMetadata)
		t, _ := state.observed.Load(k)
		seen = t.(time.Time)
		return false
	})
	if service.IP == "" || result.Status != meta.Status {
		return service, meta, seen, errors.New("Tidak ada respons HTTP yang dapat diverifikasi untuk layanan ini")
	}
	if result.Title != "" && len(result.Title) <= 512 {
		meta.Title = Redact(result.Title)
	}
	for _, label := range result.Technologies {
		if len(label) <= 100 && len(meta.Technologies) < 32 {
			meta.Technologies = append(meta.Technologies, Redact(label))
		}
	}
	return service, meta, seen, nil
}

func (s *Server) inspectHTTPX(c *gin.Context) {
	if !pentester(c) {
		return
	}
	var input struct {
		Port int `json:"port"`
	}
	if !bindLimit(c, &input, 1024) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	project, id := c.Param("projectID"), c.Param("assetID")
	var asset ScopeAsset
	if !uuid.MatchString(id) {
		fail(c, 404, "Aset tidak ditemukan")
		return
	}
	err := s.DB.QueryRow(ctx, "SELECT id::text,kind,value,environment,ports,path FROM assets WHERE project_id=$1 AND id=$2", project, id).Scan(&asset.ID, &asset.Kind, &asset.Value, &asset.Environment, &asset.Ports, &asset.Path)
	if isMissing(err) {
		fail(c, 404, "Aset tidak ditemukan")
		return
	}
	if err != nil {
		dbFail(c, err)
		return
	}
	targets, err := scanTargets([]ScopeAsset{asset})
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	var selected ScanTarget
	for _, target := range targets {
		address, err := parseNucleiTarget(target.URL, "")
		if err == nil && address.Port == strconv.Itoa(input.Port) {
			selected = target
			break
		}
	}
	if selected.URL == "" {
		fail(c, 400, "Pilih satu port dalam scope aset")
		return
	}
	select {
	case httpxSlots <- struct{}{}:
		defer func() { <-httpxSlots }()
	default:
		fail(c, 429, "Pemeriksaan httpx sedang penuh. Coba kembali.")
		return
	}
	cfg, err := ScanConfigFromEnv()
	if err != nil {
		fail(c, 500, "Konfigurasi jaringan httpx tidak valid")
		return
	}
	service, meta, seen, err := inspectService(ctx, selected, cfg)
	if err != nil {
		fail(c, 502, err.Error())
		return
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		dbFail(c, err)
		return
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO httpx_observations(project_id,asset_id,origin,ip,observed_at,service_details)
		VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(project_id,asset_id,origin) DO UPDATE SET ip=excluded.ip,
		observed_at=excluded.observed_at,service_details=excluded.service_details WHERE httpx_observations.observed_at<=excluded.observed_at`, project, id, service.Origin, service.IP, seen, raw)
	if err != nil {
		dbFail(c, err)
		return
	}
	c.JSON(200, gin.H{"url": selected.URL, "status": meta.Status})
}

type httpxResult struct {
	Status       int      `json:"status_code"`
	Title        string   `json:"title"`
	Technologies []string `json:"tech"`
}

func readHTTPX(ctx context.Context, localURL string) (httpxResult, error) {
	dir, err := os.MkdirTemp("", "findingtrail-httpx-")
	if err != nil {
		return httpxResult{}, err
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(ctx, "/usr/local/bin/httpx", "-u", localURL, "-nfs", "-allow", "127.0.0.1/32", "-duc", "-silent", "-no-stdin", "-no-color", "-json", "-ob", "-sc", "-title", "-td", "-threads", "1", "-retries", "0", "-timeout", "10")
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "XDG_CONFIG_HOME=" + dir, "XDG_CACHE_HOME=" + dir, "TMPDIR=" + dir}
	out, err := cmd.Output()
	if err != nil {
		return httpxResult{}, errors.New("httpx gagal dijalankan atau melewati batas waktu")
	}
	return parseHTTPXOutput(out)
}

func parseHTTPXOutput(out []byte) (httpxResult, error) {
	var result httpxResult
	if len(bytes.TrimSpace(out)) == 0 {
		return result, errors.New("httpx selesai tanpa hasil HTTP untuk layanan pada port yang dipilih")
	}
	if err := json.Unmarshal(out, &result); err != nil || result.Status < 100 || result.Status > 599 {
		return httpxResult{}, errors.New("Hasil httpx tidak memuat observasi HTTP yang valid")
	}
	return result, nil
}
