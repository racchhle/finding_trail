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

func TestCORSScanProfileAPI(t *testing.T) {
	s, r := testServer(t)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Synthetic CORS scan API"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p)
	base := "/api/projects/" + p
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": "https://scan.example.test/api", "environment": "test"}, 201)["id"].(string)
	input := map[string]any{"assetIds": []string{asset}, "profileId": corsMisconfigurationScanProfile}
	call(t, r, alice, "POST", base+"/scan-schedules", input, 400)
	call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": corsMisconfigurationScanProfile, "parameters": []string{"q"}}, 400)
	id := call(t, r, alice, "POST", base+"/scans", input, 202)["id"].(string)
	job := call(t, r, alice, "GET", base+"/scans/"+id, nil, 200)["job"].(map[string]any)
	if job["profileId"] != corsMisconfigurationScanProfile || job["templateVersion"] != corsMisconfigurationScanProfile {
		t.Fatalf("CORS profile not persisted: %#v", job)
	}
	targets := job["targets"].([]any)
	if len(targets) != 1 {
		t.Fatalf("unexpected CORS targets: %#v", targets)
	}
	if _, exists := targets[0].(map[string]any)["parameters"]; exists {
		t.Fatalf("CORS target unexpectedly has injection parameters: %#v", targets)
	}
	call(t, r, alice, "POST", base+"/scans/"+id+"/cancel", nil, 200)
}

func TestCORSWorkerIntegration(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") == corsProbeOrigin {
			w.Header().Set("Access-Control-Allow-Origin", corsProbeOrigin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		_, _ = io.WriteString(w, "synthetic CORS response body")
	}))
	defer fixture.Close()
	ctx := context.Background()
	s, r := testServer(t)
	lock := scanTestLock(t, s)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Synthetic CORS worker fixture"}, 201)["id"].(string)
	defer s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": fixture.URL + "/api", "environment": "test"}, 201)["id"].(string)
	id := call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": corsMisconfigurationScanProfile}, 202)["id"].(string)
	work, err := s.claimScan(ctx, lock.Conn().PgConn().PID())
	if err != nil || work == nil || work.Profile != corsMisconfigurationScanProfile {
		t.Fatalf("CORS claim failed: %#v %v", work, err)
	}
	s.executeScan(ctx, lock, work, ScanConfig{Rate: 1000, Timeout: 30 * time.Second, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}})
	detail := call(t, r, alice, "GET", base+"/scans/"+id, nil, 200)
	job := detail["job"].(map[string]any)
	if job["status"] != "completed" || job["requests"] != float64(2) || job["resultCount"] != float64(1) {
		t.Fatalf("unexpected CORS job: %#v", job)
	}
	items := detail["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("unexpected CORS results: %#v", items)
	}
	result := items[0].(map[string]any)
	if result["templateId"] != "cors-reflected-origin-credentials-v1" || result["severity"] != "medium" || result["endpoint"] != fixture.URL+"/api" {
		t.Fatalf("unexpected CORS finding: %#v", result)
	}
	messages := ""
	for _, raw := range detail["events"].([]any) {
		messages += raw.(map[string]any)["message"].(string) + "\n"
	}
	if !strings.Contains(messages, "Memulai pemeriksaan CORS") || !strings.Contains(messages, `Origin "null"`) || strings.Contains(messages, "synthetic CORS response body") {
		t.Fatalf("unexpected CORS live log:\n%s", messages)
	}
}
