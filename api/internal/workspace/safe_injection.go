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

type safeInjectionResponse struct {
	status      int
	contentType string
	body        string
}

const (
	xssReflectionPayload = `ftxss<>&"'`
	sqlBaselinePayload   = "1"
	sqlTruePayload       = "1 AND 1=1"
	sqlFalsePayload      = "1 AND 1=2"
)

func safeInjectionLogEndpoint(base *url.URL) string {
	const maxRunes = 160
	endpoint := []rune(base.String())
	if len(endpoint) > maxRunes {
		return string(endpoint[:maxRunes-1]) + "…"
	}
	return string(endpoint)
}

func reportSafeInjectionRequest(state *scanRunState, targetNumber, phase string, base *url.URL, parameter, payload string) {
	state.report(fmt.Sprintf("%s · %s · GET %s · parameter %q · payload %q", targetNumber, phase, safeInjectionLogEndpoint(base), parameter, payload))
}

func requestSafeInjection(ctx context.Context, client *http.Client, base *url.URL, parameter, value string) (safeInjectionResponse, error) {
	u := *base
	u.RawQuery = url.Values{parameter: {value}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return safeInjectionResponse{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return safeInjectionResponse{}, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return safeInjectionResponse{}, errors.New("Respons pengujian injeksi aman tidak dapat dibaca")
	}
	return safeInjectionResponse{status: res.StatusCode, contentType: res.Header.Get("Content-Type"), body: string(data)}, nil
}

func safeInjectionFinding(target ScanTarget, parameter, templateID string) NucleiRow {
	u, _ := url.Parse(target.URL)
	u.RawQuery = url.Values{parameter: {"[redacted]"}}.Encode()
	row := NucleiRow{TemplateID: templateID, Endpoint: u.String()}
	switch templateID {
	case "safe-reflected-xss-v1":
		row.Title = "Potensi reflected XSS dari karakter HTML yang tidak di-encoding"
		row.Severity = "medium"
		row.Description = "Parameter GET memantulkan karakter HTML tanpa encoding. Ini indikasi awal, bukan bukti eksekusi JavaScript; validasi manual di lingkungan uji tetap diperlukan."
		row.Recommendation = "Gunakan encoding sesuai konteks output dan tinjau Content Security Policy."
	case "safe-executed-xss-v1":
		row.Title = "Reflected XSS terkonfirmasi melalui eksekusi JavaScript"
		row.Severity = "high"
		row.Description = "Payload marker tidak berbahaya dieksekusi oleh Chromium headless terisolasi dan mengubah atribut DOM. Tidak ada cookie, data, atau koneksi eksternal yang diambil."
		row.Recommendation = "Gunakan encoding sesuai konteks output, parameterized rendering, dan Content Security Policy yang ketat."
	default:
		row.Title = "Potensi SQL injection berbasis perbandingan boolean"
		row.Severity = "high"
		row.Description = "Pasangan kondisi boolean tetap menghasilkan perbedaan respons yang konsisten. Tidak ada query enumerasi atau pengambilan isi database; respons hanya dibandingkan dan tidak disimpan."
		row.Recommendation = "Gunakan parameterized query dan validasi input pada endpoint yang terindikasi."
	}
	row.SourceSeverity = row.Severity
	digest := sha256.Sum256([]byte(templateID + "\x00" + row.Endpoint))
	row.Fingerprint = hex.EncodeToString(digest[:])
	return row
}

func runSafeInjection(ctx context.Context, targets []ScanTarget, cfg ScanConfig, state *scanRunState, onResult func(NucleiRow, ScanTarget) error) error {
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ticker := time.NewTicker(time.Second / time.Duration(cfg.Rate))
	defer ticker.Stop()
	client := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for targetIndex, target := range targets {
		targetNumber := fmt.Sprintf("Target %d/%d", targetIndex+1, len(targets))
		state.report(targetNumber + ": menyiapkan gateway")
		err := func() error {
			gateway, err := newScanGateway(childCtx, target, cfg.Allow, cfg.DenyHosts, ticker, state)
			if err != nil {
				return errors.New("Gateway scan tidak tersedia")
			}
			defer gateway.Close()
			var browserProxy *xssBrowserProxy
			if cfg.Browser != "" {
				browserProxy, err = newXSSBrowserProxy(gateway.URL)
				if err != nil {
					return errors.New("Proxy browser tidak tersedia")
				}
				defer browserProxy.Close()
			}
			base, _ := url.Parse(target.URL)
			local, _ := url.Parse(gateway.URL)
			local.Path = base.Path
			reportRequest := func(phase, parameter, payload string) {
				reportSafeInjectionRequest(state, targetNumber, phase, base, parameter, payload)
			}
			request := func(phase, parameter, payload string) (safeInjectionResponse, error) {
				reportRequest(phase, parameter, payload)
				response, requestErr := requestSafeInjection(childCtx, client, local, parameter, payload)
				if requestErr != nil {
					state.report(fmt.Sprintf("%s · %s · parameter %q · request gagal", targetNumber, phase, parameter))
					return response, requestErr
				}
				state.report(fmt.Sprintf("%s · %s · parameter %q · respons HTTP %d · Content-Type %q · body %d byte", targetNumber, phase, parameter, response.status, response.contentType, len(response.body)))
				return response, nil
			}
			for _, parameter := range target.Parameters {
				state.report(targetNumber + " · parameter " + parameter + ": memeriksa reflected XSS")
				probe, err := request("reflected XSS", parameter, xssReflectionPayload)
				if err != nil {
					return err
				}
				reflected := probe.status == http.StatusOK && strings.Contains(strings.ToLower(probe.contentType), "text/html") && strings.Contains(probe.body, xssReflectionPayload)
				if !reflected {
					state.report(targetNumber + " · parameter " + parameter + ": refleksi HTML mentah tidak ditemukan; konfirmasi JavaScript dilewati")
				} else {
					state.report(targetNumber + " · parameter " + parameter + ": refleksi HTML ditemukan")
					if err = onResult(safeInjectionFinding(target, parameter, "safe-reflected-xss-v1"), target); err != nil {
						return err
					}
					if browserProxy == nil {
						state.report(targetNumber + " · parameter " + parameter + ": konfirmasi JavaScript dilewati; Chromium tidak dikonfigurasi")
					} else {
						state.report(targetNumber + " · parameter " + parameter + ": menjalankan konfirmasi JavaScript di Chromium")
						executed, browserErr := confirmXSSExecution(childCtx, cfg.Browser, browserProxy.URL, local, parameter, func(payload string) {
							reportRequest("eksekusi JavaScript · Chromium", parameter, payload)
						})
						if browserErr != nil {
							state.report(targetNumber + " · parameter " + parameter + ": konfirmasi eksekusi JavaScript gagal")
							return browserErr
						}
						if executed {
							state.report(targetNumber + " · parameter " + parameter + ": eksekusi JavaScript terkonfirmasi")
							if err = onResult(safeInjectionFinding(target, parameter, "safe-executed-xss-v1"), target); err != nil {
								return err
							}
						} else {
							state.report(targetNumber + " · parameter " + parameter + ": eksekusi JavaScript tidak terkonfirmasi; marker DOM tidak ditemukan")
						}
					}
				}
				state.report(targetNumber + " · parameter " + parameter + ": memeriksa SQL injection boolean")
				baseline, err := request("SQL boolean · baseline 1/2", parameter, sqlBaselinePayload)
				if err == nil {
					var repeated safeInjectionResponse
					repeated, err = request("SQL boolean · baseline 2/2", parameter, sqlBaselinePayload)
					if err == nil {
						stable := baseline.status == http.StatusOK && repeated.status == baseline.status && repeated.body == baseline.body
						if !stable {
							state.report(fmt.Sprintf("%s · parameter %q · SQL boolean · baseline tidak stabil atau bukan HTTP 200; kondisi true/false tidak dikirim", targetNumber, parameter))
						} else {
							state.report(fmt.Sprintf("%s · parameter %q · SQL boolean · baseline stabil · HTTP %d · kedua body identik", targetNumber, parameter, baseline.status))
							var positive, negative safeInjectionResponse
							positive, err = request("SQL boolean · kondisi true", parameter, sqlTruePayload)
							if err == nil {
								negative, err = request("SQL boolean · kondisi false", parameter, sqlFalsePayload)
							}
							if err == nil {
								trueStatusSame := positive.status == baseline.status
								trueBodySame := positive.body == baseline.body
								falseStatusSame := negative.status == baseline.status
								falseBodySame := negative.body == baseline.body
								indication := trueStatusSame && trueBodySame && (!falseStatusSame || !falseBodySame)
								verdict := "tidak ada indikasi SQL injection boolean"
								if indication {
									verdict = "indikasi SQL injection boolean ditemukan"
								}
								state.report(fmt.Sprintf("%s · parameter %q · SQL boolean · kondisi true: status sama=%t, body sama=%t · kondisi false: status sama=%t, body sama=%t · %s", targetNumber, parameter, trueStatusSame, trueBodySame, falseStatusSame, falseBodySame, verdict))
								if indication {
									err = onResult(safeInjectionFinding(target, parameter, "safe-boolean-sqli-v1"), target)
								}
							}
						}
					}
				}
				if err != nil {
					return err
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
	state.report("Seluruh parameter selesai diperiksa")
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
