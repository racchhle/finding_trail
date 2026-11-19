//go:build integration

package workspace

import (
	"context"
	"testing"
)

func TestAssetMapImport(t *testing.T) {
	s, r := testServer(t)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Asset map fixture"}, 201)["id"].(string)
	t.Cleanup(func() { s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", project) })
	base := "/api/projects/" + project
	add := func(kind, value string) string {
		return call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": kind, "value": value, "environment": "test"}, 201)["id"].(string)
	}
	domain := add("domain", "map.example.test")
	ip := add("ip", "192.0.2.4")
	path := base + "/assets/" + domain + "/map"
	call(t, r, alice, "POST", base+"/members", map[string]any{"role": "developer", "subject": bob}, 201)
	call(t, r, bob, "GET", path, nil, 403)
	call(t, r, outsider, "GET", path, nil, 404)
	other := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Other map project fixture"}, 201)["id"].(string)
	t.Cleanup(func() { s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", other) })
	call(t, r, alice, "GET", "/api/projects/"+other+"/assets/"+domain+"/map", nil, 404)
	call(t, r, alice, "POST", path, map[string]any{"ips": []string{"192.0.2.5", "invalid"}}, 400)
	if rows := call(t, r, alice, "GET", path, nil, 200)["items"].([]any); len(rows) != 0 {
		t.Fatalf("invalid batch partially imported: %v", rows)
	}
	input := map[string]any{"ips": []string{"192.0.2.4", "::ffff:192.0.2.4"}}
	for range 2 {
		call(t, r, alice, "POST", path, input, 200)
	}
	if rows := call(t, r, alice, "GET", path, nil, 200)["items"].([]any); len(rows) != 1 {
		t.Fatalf("import did not deduplicate: %v", rows)
	}
	rows := call(t, r, alice, "GET", base+"/assets/"+ip+"/map", nil, 200)["items"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["assetValue"] != "map.example.test" {
		t.Fatalf("missing domain on IP map: %v", rows)
	}
}
