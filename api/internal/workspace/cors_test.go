package workspace

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestCORSFindingClassification(t *testing.T) {
	target := ScanTarget{URL: "https://api.example.test/v1"}
	for _, test := range []struct {
		name         string
		origin       string
		allowOrigin  []string
		credentials  string
		wantTemplate string
		wantSeverity string
	}{
		{name: "arbitrary origin with credentials", origin: corsProbeOrigin, allowOrigin: []string{corsProbeOrigin}, credentials: "true", wantTemplate: "cors-reflected-origin-credentials-v1", wantSeverity: "medium"},
		{name: "arbitrary origin without credentials", origin: corsProbeOrigin, allowOrigin: []string{corsProbeOrigin}, wantTemplate: "cors-reflected-origin-v1", wantSeverity: "low"},
		{name: "null origin with credentials", origin: "null", allowOrigin: []string{"null"}, credentials: "TRUE", wantTemplate: "cors-null-origin-credentials-v1", wantSeverity: "medium"},
		{name: "null origin without credentials", origin: "null", allowOrigin: []string{"null"}, wantTemplate: "cors-null-origin-v1", wantSeverity: "low"},
		{name: "wildcard with credentials is not credentialed access", origin: corsProbeOrigin, allowOrigin: []string{"*"}, credentials: "true", wantTemplate: "cors-wildcard-credentials-v1", wantSeverity: "low"},
		{name: "wildcard is informational", origin: corsProbeOrigin, allowOrigin: []string{"*"}, wantTemplate: "cors-wildcard-origin-v1", wantSeverity: "info"},
		{name: "different trusted origin", origin: corsProbeOrigin, allowOrigin: []string{"https://trusted.example.test"}, credentials: "true"},
		{name: "multiple allow origin headers", origin: corsProbeOrigin, allowOrigin: []string{corsProbeOrigin, corsProbeOrigin}, credentials: "true"},
		{name: "invalid origin list", origin: corsProbeOrigin, allowOrigin: []string{corsProbeOrigin + ", null"}, credentials: "true"},
	} {
		t.Run(test.name, func(t *testing.T) {
			header := http.Header{}
			for _, value := range test.allowOrigin {
				header.Add("Access-Control-Allow-Origin", value)
			}
			if test.credentials != "" {
				header.Set("Access-Control-Allow-Credentials", test.credentials)
			}
			row, ok := corsFinding(target, test.origin, header)
			if ok != (test.wantTemplate != "") {
				t.Fatalf("finding presence = %t, want template %q", ok, test.wantTemplate)
			}
			if !ok {
				return
			}
			if row.TemplateID != test.wantTemplate || row.Severity != test.wantSeverity || row.SourceSeverity != test.wantSeverity {
				t.Fatalf("unexpected classification: %#v", row)
			}
			if row.Endpoint != target.URL || row.Fingerprint == "" || row.Title == "" || row.Description == "" || row.Recommendation == "" {
				t.Fatalf("incomplete finding: %#v", row)
			}
		})
	}
}

func TestRunCORS(t *testing.T) {
	for _, test := range []struct {
		name, mode, wantTemplate string
	}{
		{name: "reflected origin", mode: "reflect", wantTemplate: "cors-reflected-origin-credentials-v1"},
		{name: "wildcard reported once", mode: "wildcard", wantTemplate: "cors-wildcard-origin-v1"},
		{name: "fixed trusted origin", mode: "safe"},
	} {
		t.Run(test.name, func(t *testing.T) {
			origins := []string{}
			fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/data" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Errorf("unsafe CORS request: %s %s", r.Method, r.URL.Path)
				}
				origin := r.Header.Get("Origin")
				origins = append(origins, origin)
				switch test.mode {
				case "reflect":
					if origin == corsProbeOrigin {
						w.Header().Set("Access-Control-Allow-Origin", origin)
						w.Header().Set("Access-Control-Allow-Credentials", "true")
					}
				case "wildcard":
					w.Header().Set("Access-Control-Allow-Origin", "*")
				case "safe":
					w.Header().Set("Access-Control-Allow-Origin", "https://trusted.example.test")
				}
				_, _ = io.WriteString(w, "synthetic private response")
			}))
			defer fixture.Close()
			targets, err := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: fixture.URL + "/api/data"}})
			if err != nil {
				t.Fatal(err)
			}
			cfg := ScanConfig{Rate: 1000, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
			rows := []NucleiRow{}
			messages := []string{}
			state := &scanRunState{progress: func(message string) { messages = append(messages, message) }}
			err = runCORS(context.Background(), targets, cfg, state, func(row NucleiRow, target ScanTarget) error {
				rows = append(rows, row)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(origins) != 2 || origins[0] != corsProbeOrigin || origins[1] != "null" {
				t.Fatalf("unexpected probes: %#v", origins)
			}
			if test.wantTemplate == "" {
				if len(rows) != 0 {
					t.Fatalf("safe response produced findings: %#v", rows)
				}
			} else if len(rows) != 1 || rows[0].TemplateID != test.wantTemplate {
				t.Fatalf("unexpected findings: %#v", rows)
			}
			progress := strings.Join(messages, "\n")
			for _, detail := range []string{
				"Validasi per koneksi: host target, DNS/IP, CIDR, dan host terlarang",
				"Gateway loopback siap · scope: method GET/HEAD, path target, tanpa query",
				"Header: Origin diteruskan khusus CORS · Authorization/Cookie tidak diteruskan · redirect nonaktif",
				"Batas: rate 1000 request/detik · timeout upstream 8 detik · respons 1 MiB/request, 16 MiB/job",
				"GET " + fixture.URL + "/api/data",
				"respons HTTP 200",
			} {
				if !strings.Contains(progress, detail) {
					t.Errorf("gateway detail %q not reported:\n%s", detail, progress)
				}
			}
			if strings.Contains(progress, "synthetic private response") {
				t.Fatalf("response body leaked into live log: %s", progress)
			}
			if state.requests.Load() != 2 || state.successful.Load() != 2 {
				t.Fatalf("unexpected request accounting: requests=%d successful=%d", state.requests.Load(), state.successful.Load())
			}
		})
	}
}
