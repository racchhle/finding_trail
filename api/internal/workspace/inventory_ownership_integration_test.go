//go:build integration

package workspace

import (
	"context"
	"testing"
)

func TestDiscoveryOwnershipReview(t *testing.T) {
	s, r := testServer(t)
	ctx := context.Background()
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Ownership fixture"}, 201)["id"].(string)
	defer s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	inventory := base + "/inventory"
	review := inventory + "/ownership"
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": bob, "role": "developer"}, 201)
	call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": "ownership.test", "environment": "test"}, 201)
	if _, err := s.DB.Exec(ctx, "INSERT INTO certificate_hosts(project_id,environment,hostname) VALUES ($1,'test','api.ownership.test'),($1,'prod','api.ownership.test')", project); err != nil {
		t.Fatal(err)
	}

	item := func(query string) map[string]any {
		t.Helper()
		rows := call(t, r, alice, "GET", inventory+query, nil, 200)["items"].([]any)
		if len(rows) != 1 {
			t.Fatalf("expected one inventory row, got %v", rows)
		}
		return rows[0].(map[string]any)
	}
	selected := item("?ownership=pending&environment=test")
	if selected["value"] != "api.ownership.test" || selected["ownership"] == nil {
		t.Fatalf("discovery not pending: %v", selected)
	}
	ownership := selected["ownership"].(map[string]any)
	sources := ownership["sources"].([]any)
	if ownership["status"] != "pending" || ownership["version"] != float64(0) || len(sources) != 1 || sources[0] != "crt.sh" {
		t.Fatalf("incorrect pending state: %v", ownership)
	}

	input := map[string]any{"hostname": "api.ownership.test", "environment": "test", "status": "excluded", "note": "Managed by a third party", "version": 0}
	call(t, r, outsider, "POST", review, input, 404)
	call(t, r, bob, "POST", review, input, 403)
	input["hostname"] = "ownership.test"
	call(t, r, alice, "POST", review, input, 404)
	input["hostname"], input["note"] = "api.ownership.test", " "
	call(t, r, alice, "POST", review, input, 400)
	input["note"] = "Managed by a third party"
	call(t, r, alice, "POST", review, input, 201)
	input["status"], input["note"] = "confirmed", "Verified with the service team"
	call(t, r, alice, "POST", review, input, 409)
	selected = item("?status=found&ownership=excluded&environment=test")
	excluded := selected["ownership"].(map[string]any)
	if excluded["note"] != "Managed by a third party" || excluded["reviewer"] != alice || selected["asset"] != nil {
		t.Fatalf("incorrect excluded state: %v", selected)
	}
	rows := call(t, r, alice, "GET", inventory+"?ownership=pending&environment=test", nil, 200)["items"].([]any)
	if len(rows) != 0 {
		t.Fatalf("excluded asset still pending: %v", rows)
	}
	if item("?ownership=pending&environment=prod")["value"] != "api.ownership.test" {
		t.Fatal("review changed another environment")
	}

	input["version"] = 1
	call(t, r, alice, "POST", review, input, 201)
	selected = item("?ownership=confirmed&environment=test")
	if selected["asset"] != nil || selected["ownership"].(map[string]any)["version"] != float64(2) {
		t.Fatalf("review changed scope or lost version: %v", selected)
	}
	input["version"], input["status"], input["note"] = 2, "pending", "Ownership needs another review"
	call(t, r, alice, "POST", review, input, 201)
	if item("?ownership=pending&environment=test")["ownership"].(map[string]any)["version"] != float64(3) {
		t.Fatal("pending review was not restored")
	}
}
