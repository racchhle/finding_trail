//go:build integration

package workspace

import (
	"context"
	"testing"
)

func TestCoverageUsesLatestJobPerScopedAsset(t *testing.T) {
	s, r := testServer(t)
	ctx := context.Background()
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Coverage fixture"}, 201)["id"].(string)
	defer s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	add := func(name string) string {
		return call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": name + ".example.test", "ports": "443,8443", "environment": "test"}, 201)["id"].(string)
	}
	job := func(asset, status string) {
		id := call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": scanProfile}, 202)["id"]
		if _, err := s.DB.Exec(ctx, "UPDATE scan_jobs SET status=$2 WHERE id=$1", id, status); err != nil {
			t.Fatal(err)
		}
	}
	done := add("done")
	job(done, "completed")
	stopped := add("stopped")
	job(stopped, "completed")
	job(stopped, "cancelled")
	jobs := call(t, r, alice, "GET", base+"/scans?assetId="+stopped+"&limit=1", nil, 200)
	if jobs["hasMore"] != true || jobs["items"].([]any)[0].(map[string]any)["status"] != "cancelled" {
		t.Fatalf("unexpected latest asset job: %v", jobs)
	}
	jobs = call(t, r, alice, "GET", base+"/scans?assetId="+stopped+"&limit=1&offset=1", nil, 200)
	if jobs["hasMore"] != false || jobs["items"].([]any)[0].(map[string]any)["status"] != "completed" {
		t.Fatalf("unexpected older asset job: %v", jobs)
	}
	job(add("waiting"), "queued")
	add("unscanned")
	summary := call(t, r, alice, "GET", base+"/summary", nil, 200)["coverage"].(map[string]any)
	for _, key := range []string{"completed", "active", "stopped", "unscanned"} {
		if summary[key] != float64(1) {
			t.Fatalf("wrong summary: %v", summary)
		}
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	doc, err := loadReport(ctx, tx, project, alice, reportInput{})
	if err != nil || doc.Coverage != (scanCoverage{Completed: 1, Active: 1, Stopped: 1, Unscanned: 1}) {
		t.Fatalf("wrong PDF snapshot: %+v (%v)", doc.Coverage, err)
	}
}
