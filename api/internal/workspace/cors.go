package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const corsProbeOrigin = "https://findingtrail-cors.invalid"

func corsFinding(target ScanTarget, origin string, header http.Header) (NucleiRow, bool) {
	allowed := header.Values("Access-Control-Allow-Origin")
	if len(allowed) != 1 {
		return NucleiRow{}, false
	}
	allowedOrigin := strings.TrimSpace(allowed[0])
	if allowedOrigin == "" || strings.Contains(allowedOrigin, ",") || allowedOrigin != "*" && allowedOrigin != origin {
		return NucleiRow{}, false
	}
	credentials := len(header.Values("Access-Control-Allow-Credentials")) == 1 && strings.EqualFold(strings.TrimSpace(header.Get("Access-Control-Allow-Credentials")), "true")
	row := NucleiRow{Endpoint: target.URL}
	switch {
	case allowedOrigin == "*" && credentials:
		row.TemplateID = "cors-wildcard-credentials-v1"
		row.Title = "CORS wildcard dipadukan dengan Allow-Credentials"
		row.Severity = "low"
		row.Description = "Endpoint mengembalikan Access-Control-Allow-Origin * bersama Access-Control-Allow-Credentials true. Browser menolak kombinasi ini untuk permintaan ber credential, tetapi konfigurasinya tidak valid dan respons tanpa credential tetap dapat dibaca lintas origin."
		row.Recommendation = "Gunakan daftar origin yang eksplisit. Jangan aktifkan credential kecuali diperlukan dan jangan padukannya dengan wildcard."
	case allowedOrigin == "*":
		row.TemplateID = "cors-wildcard-origin-v1"
		row.Title = "CORS mengizinkan semua origin tanpa credential"
		row.Severity = "info"
		row.Description = "Endpoint mengembalikan Access-Control-Allow-Origin *. Respons tanpa credential dapat dibaca oleh origin mana pun. Ini dapat disengaja untuk API publik dan bukan bukti kebocoran data."
		row.Recommendation = "Pastikan endpoint memang dimaksudkan untuk akses publik. Bila tidak, batasi Access-Control-Allow-Origin ke origin tepercaya."
	case origin == "null" && credentials:
		row.TemplateID = "cors-null-origin-credentials-v1"
		row.Title = "CORS mengizinkan origin null dengan credential"
		row.Severity = "medium"
		row.Description = "Endpoint menerima origin null dan Access-Control-Allow-Credentials true. Origin null dapat muncul dari dokumen bersandbox sehingga respons ber credential berpotensi dapat dibaca lintas origin; dampak data belum divalidasi."
		row.Recommendation = "Hapus null dari daftar origin yang diizinkan dan gunakan origin aplikasi yang eksplisit."
	case origin == "null":
		row.TemplateID = "cors-null-origin-v1"
		row.Title = "CORS mengizinkan origin null"
		row.Severity = "low"
		row.Description = "Endpoint mengembalikan Access-Control-Allow-Origin null untuk permintaan dengan Origin null. Respons tanpa credential dapat dibaca dari konteks yang menghasilkan origin null; tidak ada data terproteksi yang diambil oleh pemeriksaan ini."
		row.Recommendation = "Hapus null dari daftar origin yang diizinkan kecuali terdapat kebutuhan yang terdokumentasi."
	case credentials:
		row.TemplateID = "cors-reflected-origin-credentials-v1"
		row.Title = "CORS memantulkan origin arbitrer dengan credential"
		row.Severity = "medium"
		row.Description = "Endpoint memantulkan origin arbitrer dan mengaktifkan Access-Control-Allow-Credentials. Browser dari origin tersebut berpotensi dapat membaca respons dengan credential pengguna; pemeriksaan tidak memakai autentikasi atau mengambil data pengguna."
		row.Recommendation = "Jangan memantulkan Origin dari request. Gunakan daftar origin tepercaya yang eksplisit, aktifkan credential hanya bila perlu, dan tambahkan Vary Origin."
	default:
		row.TemplateID = "cors-reflected-origin-v1"
		row.Title = "CORS memantulkan origin arbitrer"
		row.Severity = "low"
		row.Description = "Endpoint memantulkan origin arbitrer tanpa Access-Control-Allow-Credentials true. Respons tanpa credential dapat dibaca lintas origin; pemeriksaan tidak membuktikan akses ke data terproteksi."
		row.Recommendation = "Jangan memantulkan Origin dari request. Gunakan daftar origin tepercaya yang eksplisit dan tambahkan Vary Origin."
	}
	row.SourceSeverity = row.Severity
	digest := sha256.Sum256([]byte(row.TemplateID + "\x00" + row.Endpoint))
	row.Fingerprint = hex.EncodeToString(digest[:])
	return row, true
}

func runCORS(ctx context.Context, targets []ScanTarget, cfg ScanConfig, state *scanRunState, onResult func(NucleiRow, ScanTarget) error) error {
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ticker := time.NewTicker(time.Second / time.Duration(cfg.Rate))
	defer ticker.Stop()
	client := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for targetIndex, target := range targets {
		targetNumber := fmt.Sprintf("Target %d/%d", targetIndex+1, len(targets))
		state.report(targetNumber + ": menyiapkan gateway CORS")
		state.report(targetNumber + " · Validasi per koneksi: host target, DNS/IP, CIDR, dan host terlarang")
		err := func() error {
			target.CORSMode = true
			gateway, err := newScanGateway(childCtx, target, cfg.Allow, cfg.DenyHosts, ticker, state)
			if err != nil {
				return errors.New("Gateway scan tidak tersedia")
			}
			defer gateway.Close()
			state.report(targetNumber + " · Gateway loopback siap · scope: method GET/HEAD, path target, tanpa query")
			state.report(targetNumber + " · Header: Origin diteruskan khusus CORS · Authorization/Cookie tidak diteruskan · redirect nonaktif")
			state.report(fmt.Sprintf("%s · Batas: rate %d request/detik · timeout upstream 8 detik · respons 1 MiB/request, 16 MiB/job", targetNumber, cfg.Rate))
			base, _ := url.Parse(target.URL)
			local, _ := url.Parse(gateway.URL)
			local.Path = base.Path
			reported := map[string]bool{}
			for _, origin := range []string{corsProbeOrigin, "null"} {
				state.report(fmt.Sprintf("%s · GET %s · Origin %q", targetNumber, base.String(), origin))
				req, err := http.NewRequestWithContext(childCtx, http.MethodGet, local.String(), nil)
				if err != nil {
					return errors.New("Request pemeriksaan CORS tidak dapat dibuat")
				}
				req.Header.Set("Origin", origin)
				res, err := client.Do(req)
				if err != nil {
					return errors.New("Request pemeriksaan CORS gagal")
				}
				_, readErr := io.Copy(io.Discard, res.Body)
				closeErr := res.Body.Close()
				if readErr != nil || closeErr != nil {
					return errors.New("Respons pemeriksaan CORS tidak dapat dibaca")
				}
				state.report(fmt.Sprintf("%s · Origin %q · respons HTTP %d", targetNumber, origin, res.StatusCode))
				row, ok := corsFinding(target, origin, res.Header)
				if ok && !reported[row.TemplateID] {
					if err = onResult(row, target); err != nil {
						return err
					}
					reported[row.TemplateID] = true
				}
			}
			return nil
		}()
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if state.limited.Load() {
		return errors.New("Batas request, hasil, atau ukuran respons tercapai")
	}
	if state.blocked.Load() {
		return errors.New("Koneksi di luar scope atau jaringan terlindungi diblokir")
	}
	if state.failed.Load() {
		return errors.New("Sebagian target tidak dapat diperiksa")
	}
	if state.requests.Load() == 0 || state.successful.Load() == 0 {
		return errors.New("Tidak ada pemeriksaan HTTP yang berhasil")
	}
	return nil
}
