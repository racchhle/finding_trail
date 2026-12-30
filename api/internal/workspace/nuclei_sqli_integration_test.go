//go:build integration && scanreal

package workspace

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeNucleiSQLiFixtureTemplates(t *testing.T, cache string) {
	t.Helper()
	root := filepath.Join(cache, "data", "nuclei", "nuclei-templates")
	files := map[string]string{
		filepath.Join("http", "vulnerabilities", "fixture", "sqli-tags.yaml"): `id: findingtrail-sqli-tags-fixture
info:
  name: FindingTrail SQLi tags fixture
  author: findingtrail
  severity: high
  tags: sqli
http:
  - method: GET
    path:
      - "{{BaseURL}}?q=%27"
    matchers:
      - type: word
        words: ["SQL syntax fixture"]
`,
		filepath.Join("dast", "vulnerabilities", "sqli", "sqli-fixture.yaml"): `id: findingtrail-sqli-dast-fixture
info:
  name: FindingTrail SQLi DAST fixture
  author: findingtrail
  severity: critical
  tags: sqli,dast
http:
  - pre-condition:
      - type: dsl
        dsl:
          - 'method == "GET"'
    payloads:
      injection:
        - "'"
    fuzzing:
      - part: query
        type: postfix
        mode: single
        fuzz:
          - "{{injection}}"
    stop-at-first-match: true
    matchers:
      - type: word
        words: ["SQL syntax fixture"]
`,
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRealNucleiSQLiTagsAndDAST(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, values := range r.URL.Query() {
			for _, value := range values {
				if strings.Contains(value, "'") {
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte("SQL syntax fixture"))
					return
				}
			}
		}
		_, _ = w.Write([]byte("ordinary fixture"))
	}))
	defer fixture.Close()
	targets, err := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: fixture.URL + "/api"}})
	if err != nil {
		t.Fatal(err)
	}
	targets[0].Parameters = []string{"id", "q"}
	cache := t.TempDir()
	writeNucleiSQLiFixtureTemplates(t, cache)
	cfg := ScanConfig{Binary: "/usr/local/bin/nuclei", Rate: 1000, Concurrency: 4, TemplateCache: cache, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	messages := []string{}
	state := &scanRunState{progress: func(message string) { messages = append(messages, message) }}
	rows := []NucleiRow{}
	if err = runNucleiSQLi(context.Background(), targets, cfg, state, func(row NucleiRow, target ScanTarget) error {
		rows = append(rows, row)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, row := range rows {
		found[row.TemplateID] = true
		if row.TemplateID == "findingtrail-sqli-dast-fixture" && (!strings.Contains(row.Endpoint, "%5Bredacted%5D") || strings.Contains(row.Endpoint, "%27")) {
			t.Errorf("DAST payload was not redacted from finding endpoint: %s", row.Endpoint)
		}
	}
	if !found["findingtrail-sqli-tags-fixture"] || !found["findingtrail-sqli-dast-fixture"] {
		t.Fatalf("both SQLi passes did not return findings: %#v", rows)
	}
	progress := strings.Join(messages, "\n")
	for _, detail := range []string{"Nuclei SQLi tags", "Nuclei SQLi dast", "id=", "q=", "%27", "respons HTTP 200"} {
		if !strings.Contains(progress, detail) {
			t.Errorf("SQLi live log does not contain %q:\n%s", detail, progress)
		}
	}
	if strings.Contains(progress, "SQL syntax fixture") || strings.Contains(progress, "ordinary fixture") {
		t.Fatalf("response body leaked into SQLi live log:\n%s", progress)
	}
	if strings.Index(progress, "Nuclei SQLi tags") > strings.Index(progress, "Nuclei SQLi dast") {
		t.Fatal("tags pass did not run before DAST")
	}
}
