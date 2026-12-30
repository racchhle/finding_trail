package workspace

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestRunSafeInjection(t *testing.T) {
	for _, test := range []struct {
		name, path, template string
		handler              http.HandlerFunc
	}{
		{name: "reflected XSS indication", path: "/xss", template: "safe-reflected-xss-v1", handler: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, "<html><body>%s</body></html>", r.URL.Query().Get("q"))
		}},
		{name: "boolean SQL indication", path: "/sql", template: "safe-boolean-sqli-v1", handler: func(w http.ResponseWriter, r *http.Request) {
			value := r.URL.Query().Get("q")
			if value == "1 AND 1=2" {
				io.WriteString(w, "no record")
				return
			}
			io.WriteString(w, "one synthetic record")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := httptest.NewServer(test.handler)
			defer fixture.Close()
			targets, _ := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: fixture.URL + test.path}})
			targets[0].Parameters = []string{"q"}
			cfg := ScanConfig{Rate: 1000, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
			rows := []NucleiRow{}
			messages := []string{}
			state := &scanRunState{progress: func(message string) { messages = append(messages, message) }}
			err := runSafeInjection(context.Background(), targets, cfg, state, func(row NucleiRow, target ScanTarget) error {
				rows = append(rows, row)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 || rows[0].TemplateID != test.template {
				t.Fatalf("unexpected findings: %#v", rows)
			}
			if strings.Contains(rows[0].Endpoint, "AND") || strings.Contains(rows[0].Endpoint, "<") || !strings.Contains(rows[0].Endpoint, "q=%5Bredacted%5D") {
				t.Fatalf("payload was not redacted: %s", rows[0].Endpoint)
			}
			progress := strings.Join(messages, "\n")
			if !strings.Contains(progress, "memeriksa reflected XSS") || !strings.Contains(progress, "memeriksa SQL injection boolean") {
				t.Fatalf("scan stages not reported: %#v", messages)
			}
			for _, detail := range []string{
				"GET " + fixture.URL + test.path,
				`parameter "q"`,
				`payload "ftxss<>&\"'"`,
				`payload "1 AND 1=1"`,
				`payload "1 AND 1=2"`,
				"respons HTTP 200",
				"Content-Type",
				"body ",
				"baseline stabil",
			} {
				if !strings.Contains(progress, detail) {
					t.Errorf("request detail %q not reported:\n%s", detail, progress)
				}
			}
			if count := strings.Count(progress, `payload "1"`); count != 2 {
				t.Errorf("two baseline payloads not reported, got %d:\n%s", count, progress)
			}
			if strings.Contains(progress, "one synthetic record") || strings.Contains(progress, "<html><body>") {
				t.Errorf("response body leaked into live log:\n%s", progress)
			}
		})
	}
}

func TestRunSafeInjectionRequiresStableBooleanEvidence(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.URL.Query().Get("q"))
	}))
	defer fixture.Close()
	targets, _ := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: fixture.URL}})
	targets[0].Parameters = []string{"q"}
	cfg := ScanConfig{Rate: 1000, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	called := false
	err := runSafeInjection(context.Background(), targets, cfg, &scanRunState{}, func(row NucleiRow, target ScanTarget) error {
		called = called || row.TemplateID == "safe-boolean-sqli-v1"
		return nil
	})
	if err != nil || called {
		t.Fatalf("reflected input produced SQL finding: %v %v", called, err)
	}
}
