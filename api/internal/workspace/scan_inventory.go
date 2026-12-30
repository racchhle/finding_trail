package workspace

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
)

type scanPage struct {
	status              int
	contentType, server string
	body                []byte
	checked             bool
}

// Replay the already observed base page on loopback. httpx receives no target address.
func inspectScanPage(ctx context.Context, page scanPage) (httpxResult, error) {
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", page.contentType)
		w.Header().Set("Server", page.server)
		w.WriteHeader(page.status)
		_, _ = w.Write(page.body)
	}))
	defer local.Close()
	return readHTTPX(ctx, local.URL)
}

func (s *Server) enrichScanInventory(ctx context.Context, work *scanWork, state *scanRunState) string {
	var checked, failed int
	state.report("httpx: memeriksa metadata halaman yang sudah diamati")
	state.pages.Range(func(k, v any) bool {
		if ctx.Err() != nil {
			return false
		}
		page := v.(scanPage)
		result, err := inspectScanPage(ctx, page)
		if err != nil || result.Status != page.status {
			failed++
			return true
		}
		raw, _ := state.baseResponses.Load(k)
		meta := raw.(serviceMetadata)
		if result.Title != "" && len(result.Title) <= 512 {
			meta.Title = Redact(result.Title)
		}
		for _, label := range result.Technologies {
			if len(label) <= 100 && len(meta.Technologies) < 32 {
				meta.Technologies = append(meta.Technologies, Redact(label))
			}
		}
		state.baseResponses.Store(k, meta)
		state.pages.Store(k, scanPage{checked: true})
		checked++
		return true
	})
	lines := []string{fmt.Sprintf("httpx: %d respons halaman diperiksa, %d gagal.", checked, failed)}
	state.report(lines[0])
	roots := map[[2]string]bool{}
	for _, target := range work.Targets {
		u, err := url.Parse(target.URL)
		if err != nil {
			continue
		}
		host := u.Hostname()
		key := [2]string{target.Asset.Environment, host}
		if net.ParseIP(host) != nil || !domain.MatchString(host) || roots[key] {
			continue
		}
		roots[key] = true
		if ctx.Err() != nil || state.authorize(ctx) != nil {
			break
		}
		state.report("crt.sh: memeriksa " + host)
		_, added, _, err := s.collectCertificates(ctx, work.Project, key[0], host)
		if err != nil {
			lines = append(lines, "crt.sh: "+host+" · "+err.Error())
		} else {
			lines = append(lines, fmt.Sprintf("crt.sh: %s · %d subdomain baru.", host, added))
		}
		state.report(lines[len(lines)-1])
		if ctx.Err() != nil || state.authorize(ctx) != nil {
			break
		}
		_, added, _, err = s.collectSubfinder(ctx, work.Project, key[0], host)
		if err != nil {
			lines = append(lines, "Subfinder: "+host+" · "+err.Error())
		} else {
			lines = append(lines, fmt.Sprintf("Subfinder: %s · %d subdomain baru.", host, added))
		}
		state.report(lines[len(lines)-1])
	}
	if len(roots) == 0 {
		lines = append(lines, "crt.sh dan Subfinder: tidak ada target domain.")
		state.report(lines[len(lines)-1])
	}
	return strings.Join(lines, "\n")
}
