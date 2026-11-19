//go:build integration

package workspace

import (
	"context"
	"testing"
)

func TestInventoryServiceDetail(t *testing.T) {
	s, r := testServer(t)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Service fixture"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p)
	base := "/api/projects/" + p + "/inventory"
	input := map[string]any{"hostname": "portal.example.test", "environment": "test", "port": 443, "status": 200, "observedAt": "2026-01-01T00:00:00Z", "ips": []string{"192.0.2.8"}, "title": "Portal", "technologies": []string{"Vue"}}
	call(t, r, outsider, "POST", base+"/services", input, 404)
	call(t, r, alice, "POST", base+"/services", input, 200)
	input["port"] = 8443
	call(t, r, alice, "POST", base+"/services", input, 200)
	items := call(t, r, alice, "GET", base+"?q=portal", nil, 200)["items"].([]any)
	services := items[0].(map[string]any)["services"].([]any)
	if len(services) != 2 || services[0].(map[string]any)["title"] != "Portal" {
		t.Fatal(services)
	}
	input["observedAt"] = "2025-01-01T00:00:00Z"
	call(t, r, alice, "POST", base+"/services", input, 409)
	input["thumbnail"] = "https://example.test/image"
	call(t, r, alice, "POST", base+"/services", input, 400)
}
