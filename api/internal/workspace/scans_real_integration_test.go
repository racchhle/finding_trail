//go:build integration && scanreal

package workspace

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRealScanAssetMapWithoutFindings(t *testing.T) {
	ctx := context.Background()
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.NotFound(w, r)
	}))
	defer fixture.Close()
	fixtureURL, err := url.Parse(fixture.URL)
	if err != nil {
		t.Fatal(err)
	}
	s, r := testServer(t)
	lock := scanTestLock(t, s)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Asset map scan fixture"}, 201)["id"].(string)
	defer s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{
		"kind": "api", "value": fixture.URL, "environment": "test",
	}, 201)["id"].(string)
	cfg := ScanConfig{
		Binary: "/usr/local/bin/nuclei", Templates: "/app/scan-templates", Rate: 5, Concurrency: 2,
		Timeout: 45 * time.Second, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")},
	}
	var previous string
	for range 2 {
		id := call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": scanProfile}, 202)["id"].(string)
		work, err := s.claimScan(ctx, lock.Conn().PgConn().PID())
		if err != nil || work == nil || work.ID != id {
			t.Fatal("claim failed", err)
		}
		s.executeScan(ctx, lock, work, cfg)
		var pending bool
		if err := s.DB.QueryRow(ctx, "SELECT jsonb_array_length(zap_pages)=1 AND zap_pages->0->'headers'->'X-Content-Type-Options'->>0='nosniff' FROM scan_jobs WHERE id=$1", id).Scan(&pending); err != nil || !pending {
			t.Fatalf("completed scan did not enqueue the observed header: %v", err)
		}
		items := call(t, r, alice, "GET", base+"/assets/"+asset+"/map", nil, 200)["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("expected one service observation without findings: %v", items)
		}
		var httpxCount int
		if err := s.DB.QueryRow(ctx, "SELECT count(*) FROM httpx_observations WHERE project_id=$1 AND asset_id=$2", project, asset).Scan(&httpxCount); err != nil || httpxCount != 1 {
			t.Fatalf("automatic httpx observation: %d (%v)", httpxCount, err)
		}
		entry := items[0].(map[string]any)
		if entry["origin"] != fixture.URL || entry["ip"] != fixtureURL.Hostname() ||
			entry["scanId"] != id || entry["scanStatus"] != "completed" || entry["scanHasFindings"] != false {
			t.Fatalf("incorrect observation: %v", entry)
		}
		if seen := entry["observedAt"].(string); seen == previous {
			t.Fatal("repeat scan did not refresh the observation")
		} else {
			previous = seen
		}
	}
}

func TestRealNucleiDraftsProgressAndDedup(t *testing.T) {
	ctx := context.Background()
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		switch r.URL.Path {
		case "/.git/config":
			w.Write([]byte("[core]\nrepositoryformatversion = 0\n"))
		case "/.env":
			w.Write([]byte("DB_PASSWORD=synthetic-do-not-store\n"))
		default:
			w.Write([]byte("Synthetic scan fixture"))
		}
	}))
	defer fixture.Close()
	s, r := testServer(t)
	lock := scanTestLock(t, s)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Real Nuclei synthetic test"}, 201)["id"].(string)
	defer s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", p)
	base := "/api/projects/" + p
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": fixture.URL, "environment": "synthetic-test"}, 201)["id"].(string)
	cfg := ScanConfig{Binary: "/usr/local/bin/nuclei", Templates: "/app/scan-templates", Rate: 5, Concurrency: 2, Timeout: 45 * time.Second, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	for iteration := 0; iteration < 2; iteration++ {
		id := call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": scanProfile}, 202)["id"].(string)
		work, err := s.claimScan(ctx, lock.Conn().PgConn().PID())
		if err != nil || work == nil || work.ID != id {
			t.Fatal("claim failed", err)
		}
		s.executeScan(ctx, lock, work, cfg)
		detail := call(t, r, alice, "GET", base+"/scans/"+id, nil, 200)
		job := detail["job"].(map[string]any)
		if job["status"] != "completed" {
			t.Fatalf("real scanner failed: %v", job)
		}
		items := detail["items"].([]any)
		if len(items) != 2 {
			t.Fatalf("real scanner expected two findings, got %v", items)
		}
		for _, item := range items {
			result := item.(map[string]any)
			if result["created"] != (iteration == 0) {
				t.Fatal("duplicate result incorrectly created")
			}
			finding := call(t, r, alice, "GET", base+"/findings/"+result["findingId"].(string), nil, 200)
			if finding["status"] != "draft" || strings.Contains(finding["endpoint"].(string), "127.0.0.1:") && !strings.HasPrefix(finding["endpoint"].(string), fixture.URL) {
				t.Fatal("incorrect source mapping")
			}
			if strings.Contains(finding["description"].(string), "synthetic-do-not-store") {
				t.Fatal("raw fixture secret persisted")
			}
		}
		if iteration == 0 {
			s.DB.Exec(ctx, "UPDATE findings SET title='Reviewed by pentester',severity='low' WHERE project_id=$1", p)
		}
	}
	var count int
	s.DB.QueryRow(ctx, "SELECT count(*) FROM findings WHERE project_id=$1 AND title='Reviewed by pentester' AND severity='low'", p).Scan(&count)
	if count != 2 {
		t.Fatal("repeat scan overwrote reviewed findings")
	}
	// Default egress policy must reject the same local fixture without an explicit lab allowlist.
	id := call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": scanProfile}, 202)["id"].(string)
	work, err := s.claimScan(ctx, lock.Conn().PgConn().PID())
	if err != nil || work == nil {
		t.Fatal(err)
	}
	cfg.Allow = nil
	s.executeScan(ctx, lock, work, cfg)
	if call(t, r, alice, "GET", base+"/scans/"+id, nil, 200)["job"].(map[string]any)["status"] != "incomplete" {
		t.Fatal("private fixture accepted without allowlist")
	}
}

// Verify persistence before scan completion, cancellation of a running process, and time bounds.
func TestRealNucleiLiveResultsCancelAndTimeout(t *testing.T) {
	ctx := context.Background()
	reached := make(chan struct{}, 1)
	var slow atomic.Bool
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if slow.Load() {
			select {
			case reached <- struct{}{}:
			default:
			}
			<-r.Context().Done()
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path == "/.git/config" {
			w.Write([]byte("[core]\nrepositoryformatversion = 0\n"))
			return
		}
		w.Write([]byte("synthetic fixture"))
	}))
	defer fixture.Close()
	s, r := testServer(t)
	lock := scanTestLock(t, s)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Live scanner fixture"}, 201)["id"].(string)
	defer s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", p)
	base := "/api/projects/" + p
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": fixture.URL, "environment": "synthetic"}, 201)["id"].(string)
	cfg := ScanConfig{Binary: "/usr/local/bin/nuclei", Templates: "/app/scan-templates", Rate: 5, Concurrency: 2, Timeout: 30 * time.Second, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	create := func() *scanWork {
		t.Helper()
		call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": scanProfile}, 202)
		work, err := s.claimScan(ctx, lock.Conn().PgConn().PID())
		if err != nil || work == nil {
			t.Fatal("claim", err)
		}
		return work
	}
	work := create()
	state := &scanRunState{}
	streamed := false
	err := runNuclei(ctx, work.Targets, cfg, state, func(row NucleiRow, target ScanTarget) error {
		if e := s.persistScanResult(ctx, work, row, target); e != nil {
			return e
		}
		var active bool
		e := s.DB.QueryRow(ctx, "SELECT status='running' AND result_count>0 FROM scan_jobs WHERE id=$1", work.ID).Scan(&active)
		if e == nil && active {
			streamed = true
		}
		return e
	})
	if err != nil || !streamed {
		t.Fatal("results not persisted during active scan", err)
	}
	s.DB.Exec(ctx, "UPDATE scan_jobs SET status='completed',finished_at=now() WHERE id=$1", work.ID)
	slow.Store(true)
	work = create()
	done := make(chan struct{})
	go func() { defer close(done); s.executeScan(ctx, lock, work, cfg) }()
	select {
	case <-reached:
	case <-time.After(10 * time.Second):
		t.Fatal("scanner did not reach synthetic target")
	}
	call(t, r, alice, "POST", base+"/scans/"+work.ID+"/cancel", nil, 200)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("running scan did not stop")
	}
	if call(t, r, alice, "GET", base+"/scans/"+work.ID, nil, 200)["job"].(map[string]any)["status"] != "cancelled" {
		t.Fatal("running cancellation not recorded")
	}
	work = create()
	cfg.Timeout = 500 * time.Millisecond
	s.executeScan(ctx, lock, work, cfg)
	job := call(t, r, alice, "GET", base+"/scans/"+work.ID, nil, 200)["job"].(map[string]any)
	if job["status"] != "incomplete" || job["reason"] != "Batas waktu scan tercapai" {
		t.Fatal("timeout not recorded", job)
	}
}

func TestRealNucleiTrailingSlash(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/docs" {
			http.Redirect(w, r, "/docs/", 302)
			return
		}
		if r.URL.Path != "/docs/" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte("synthetic document"))
	}))
	defer fixture.Close()
	targets, err := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: fixture.URL + "/docs/"}})
	if err != nil {
		t.Fatal(err)
	}
	cfg := ScanConfig{Binary: "/usr/local/bin/nuclei", Templates: "/app/scan-templates", Rate: 5, Concurrency: 2, Timeout: 30 * time.Second, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	found := false
	err = runNuclei(context.Background(), targets, cfg, &scanRunState{}, func(row NucleiRow, target ScanTarget) error {
		if row.TemplateID == "findingtrail-nosniff-missing" && strings.HasSuffix(row.Endpoint, "/docs/") {
			found = true
		}
		return nil
	})
	if err != nil || !found {
		t.Fatal("trailing-slash target was not examined", err)
	}
}
