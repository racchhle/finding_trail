//go:build integration && xssreal

package workspace

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSafeInjectionBrowserExecution(t *testing.T) {
	var externalHits atomic.Int64
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		externalHits.Add(1)
		w.Header().Set("Content-Type", "application/javascript")
		fmt.Fprint(w, "document.documentElement.setAttribute('data-external','blocked')")
	}))
	defer external.Close()
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, "<html><head><script src=%q></script></head><body>%s</body></html>", external.URL, r.URL.Query().Get("q"))
	}))
	defer fixture.Close()
	targets, _ := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: fixture.URL}})
	targets[0].Parameters = []string{"q"}
	cfg := ScanConfig{Rate: 1000, Browser: "/usr/bin/chromium", Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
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
	found := map[string]bool{}
	for _, row := range rows {
		found[row.TemplateID] = true
		if strings.Contains(row.Endpoint, "script") {
			t.Fatalf("browser payload was not redacted: %s", row.Endpoint)
		}
	}
	if !found["safe-reflected-xss-v1"] || !found["safe-executed-xss-v1"] {
		t.Fatalf("JavaScript execution was not confirmed: %#v", rows)
	}
	if externalHits.Load() != 0 {
		t.Fatalf("browser reached an external subresource %d times", externalHits.Load())
	}
	progress := strings.Join(messages, "\n")
	for _, detail := range []string{"GET " + fixture.URL, `parameter "q"`, `payload "<script>document.documentElement.setAttribute`, "data-ft-xss", "eksekusi JavaScript terkonfirmasi"} {
		if !strings.Contains(progress, detail) {
			t.Errorf("browser request detail %q not reported:\n%s", detail, progress)
		}
	}
}
