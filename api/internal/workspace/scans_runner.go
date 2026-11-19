package workspace

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type ScanConfig struct {
	Binary, Templates string
	Rate, Concurrency int
	Timeout           time.Duration
	Allow             []netip.Prefix
	DenyHosts         []string
}

func ScanConfigFromEnv() (ScanConfig, error) {
	cfg := ScanConfig{Binary: "/usr/local/bin/nuclei", Templates: "/opt/findingtrail/templates", Rate: 5, Concurrency: 2, Timeout: 15 * time.Minute, DenyHosts: []string{"postgres", "keycloak", "api", "web"}}
	for _, p := range []struct {
		name string
		dst  *int
		max  int
	}{{"SCAN_RATE", &cfg.Rate, 20}, {"SCAN_CONCURRENCY", &cfg.Concurrency, 4}} {
		if v := os.Getenv(p.name); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 1 || n > p.max {
				return cfg, errors.New("invalid scanner limit")
			}
			*p.dst = n
		}
	}
	if v := os.Getenv("SCAN_TIMEOUT_SECONDS"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil || n < 10 || n > 900 {
			return cfg, errors.New("invalid scanner timeout")
		}
		cfg.Timeout = time.Duration(n) * time.Second
	}
	if v := os.Getenv("SCAN_ALLOWED_CIDRS"); v != "" {
		for _, part := range strings.Split(v, ",") {
			p, e := netip.ParsePrefix(strings.TrimSpace(part))
			if e != nil {
				return cfg, errors.New("invalid scanner lab allowlist")
			}
			cfg.Allow = append(cfg.Allow, p)
		}
	}
	return cfg, nil
}
func runNuclei(ctx context.Context, targets []ScanTarget, cfg ScanConfig, state *scanRunState, onResult func(NucleiRow, ScanTarget) error) error {
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	dir, err := os.MkdirTemp("", "findingtrail-scan-")
	if err != nil {
		return errors.New("Penyimpanan sementara worker tidak tersedia")
	}
	defer os.RemoveAll(dir)
	ticker := time.NewTicker(time.Second / time.Duration(cfg.Rate))
	defer ticker.Stop()
	gateways := []*scanGateway{}
	defer func() {
		for _, g := range gateways {
			g.Close()
		}
	}()
	localTargets := []string{}
	for _, target := range targets {
		g, e := newScanGateway(childCtx, target, cfg.Allow, cfg.DenyHosts, ticker, state)
		if e != nil {
			return errors.New("Gateway scan tidak tersedia")
		}
		gateways = append(gateways, g)
		base, _ := url.Parse(target.URL)
		localURL, _ := url.Parse(g.URL)
		localURL.Path = base.Path
		localTargets = append(localTargets, localURL.String())
	}
	list := filepath.Join(dir, "targets.txt")
	if err = os.WriteFile(list, []byte(strings.Join(localTargets, "\n")+"\n"), 0600); err != nil {
		return errors.New("Daftar target tidak dapat dibuat")
	}
	cmd := exec.CommandContext(childCtx, cfg.Binary, "-l", list, "-t", cfg.Templates, "-pt", "http", "-silent", "-nc", "-jsonl", "-omit-raw", "-omit-template", "-ni", "-duc", "-dr", "-nh", "-no-stdin", "-timeout", "10", "-retries", "0", "-rl", strconv.Itoa(cfg.Rate), "-c", strconv.Itoa(cfg.Concurrency), "-bs", "1", "-rsr", "1048576")
	// Do not inherit DB credentials, proxy settings, user config, cloud tokens or scanner plugins.
	cmd.Env = []string{"HOME=" + dir, "XDG_CONFIG_HOME=" + dir, "XDG_CACHE_HOME=" + dir, "PATH=/usr/local/bin:/usr/bin:/bin",
		"DISABLE_NUCLEI_TEMPLATES_PUBLIC_DOWNLOAD=true", "DISABLE_NUCLEI_TEMPLATES_GITHUB_DOWNLOAD=true", "DISABLE_NUCLEI_TEMPLATES_GITLAB_DOWNLOAD=true", "DISABLE_NUCLEI_TEMPLATES_AWS_DOWNLOAD=true", "DISABLE_NUCLEI_TEMPLATES_AZURE_DOWNLOAD=true"}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return errors.New("Scanner tidak dapat dimulai")
	}
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 3 * time.Second
	if err = cmd.Start(); err != nil {
		return errors.New("Executable Nuclei tidak tersedia")
	}
	scanner := bufio.NewScanner(io.LimitReader(stdout, (2<<20)+1))
	scanner.Buffer(make([]byte, 4096), 128<<10)
	bytesRead, results := 0, 0
	var resultErr error
	for scanner.Scan() {
		raw := scanner.Bytes()
		bytesRead += len(raw) + 1
		results++
		if bytesRead > 2<<20 || results > 1000 {
			state.limited.Store(true)
			cancel()
			break
		}
		var event nucleiEvent
		if json.Unmarshal(raw, &event) != nil {
			resultErr = errors.New("Output scanner tidak valid")
			cancel()
			break
		}
		matched := event.Matched
		if matched == "" {
			matched = event.URL
		}
		if matched == "" {
			matched = event.Host
		}
		local, e := url.Parse(matched)
		if e != nil {
			resultErr = errors.New("Endpoint hasil scanner tidak valid")
			cancel()
			break
		}
		var target *ScanTarget
		for _, g := range gateways {
			localBase, _ := url.Parse(g.URL)
			if local.Host == localBase.Host && local.Scheme == "http" {
				original, _ := url.Parse(g.target.URL)
				original.Path = local.Path
				original.RawPath = local.RawPath
				original.RawQuery = local.RawQuery
				parsed, e := parseNucleiTarget(original.String(), "")
				if e == nil && len(MatchNucleiScope(parsed, []ScopeAsset{g.target.Asset})) == 1 {
					target = &g.target
					event.Matched = original.String()
					event.URL = event.Matched
					event.Host = g.target.URL
					event.Port = parsed.Port
				}
				break
			}
		}
		if target == nil {
			resultErr = errors.New("Hasil scanner berada di luar scope")
			cancel()
			break
		}
		safeRaw, _ := json.Marshal(event)
		row := parseNucleiRow(safeRaw)
		if row.Error != "" || row.Severity == "" || row.Target.Host == "" {
			resultErr = errors.New("Hasil scanner tidak dapat diproses")
			cancel()
			break
		}
		if e = onResult(row, *target); e != nil {
			resultErr = e
			cancel()
			break
		}
	}
	if scanner.Err() != nil {
		resultErr = errors.New("Output scanner melebihi batas atau terputus")
		cancel()
	}
	waitErr := cmd.Wait()
	if resultErr != nil {
		return resultErr
	}
	if ctx.Err() != nil {
		return ctx.Err()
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
	if waitErr != nil {
		return errors.New("Nuclei berhenti dengan kegagalan")
	}
	if state.requests.Load() == 0 || state.successful.Load() == 0 {
		return errors.New("Tidak ada pemeriksaan HTTP yang berhasil")
	}
	return nil
}
