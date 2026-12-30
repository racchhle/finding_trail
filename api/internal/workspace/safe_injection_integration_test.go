//go:build integration

package workspace

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestSafeInjectionWorkerIntegration(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") == "1 AND 1=2" {
			io.WriteString(w, "no record")
			return
		}
		io.WriteString(w, "one synthetic record")
	}))
	defer fixture.Close()
	ctx := context.Background()
	s, r := testServer(t)
	lock := scanTestLock(t, s)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Safe injection worker fixture"}, 201)["id"].(string)
	defer s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": fixture.URL, "environment": "test"}, 201)["id"].(string)
	id := call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": safeInjectionScanProfile, "parameters": []string{"q"}}, 202)["id"].(string)
	work, err := s.claimScan(ctx, lock.Conn().PgConn().PID())
	if err != nil || work == nil || work.Profile != safeInjectionScanProfile {
		t.Fatalf("safe injection claim failed: %#v %v", work, err)
	}
	s.executeScan(ctx, lock, work, ScanConfig{Rate: 1000, Timeout: 30 * time.Second, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}})
	var status, templateID, endpoint string
	if err := s.DB.QueryRow(ctx, "SELECT status,template_id,endpoint FROM scan_jobs JOIN scan_results ON scan_id=scan_jobs.id WHERE scan_jobs.id=$1", id).Scan(&status, &templateID, &endpoint); err != nil {
		t.Fatal(err)
	}
	if status != "completed" || templateID != "safe-boolean-sqli-v1" || strings.Contains(endpoint, "AND") || !strings.Contains(endpoint, "%5Bredacted%5D") {
		t.Fatalf("unexpected worker result: %s %s %s", status, templateID, endpoint)
	}
	var zapEmpty bool
	if err := s.DB.QueryRow(ctx, "SELECT zap_pages IS NULL FROM scan_jobs WHERE id=$1", id).Scan(&zapEmpty); err != nil || !zapEmpty {
		t.Fatalf("active query was queued for passive processing: %v", err)
	}
	detail := call(t, r, alice, "GET", base+"/scans/"+id, nil, 200)
	summary := detail["injectionSummary"].(map[string]any)
	if summary["xss"] != float64(0) || summary["xssExecution"] != float64(0) || summary["sqlInjection"] != float64(1) {
		t.Fatalf("unexpected injection summary: %#v", summary)
	}
	events := detail["events"].([]any)
	messages := ""
	for _, raw := range events {
		messages += raw.(map[string]any)["message"].(string) + "\n"
	}
	for _, want := range []string{"GET " + fixture.URL, `parameter "q"`, `payload "1 AND 1=1"`, `payload "1 AND 1=2"`, "baseline stabil", "kondisi true", "kondisi false", "respons HTTP 200"} {
		if !strings.Contains(messages, want) {
			t.Errorf("persisted live log does not contain %q:\n%s", want, messages)
		}
	}
	if strings.Contains(messages, "one synthetic record") {
		t.Fatalf("response body leaked into persisted live log:\n%s", messages)
	}
}
