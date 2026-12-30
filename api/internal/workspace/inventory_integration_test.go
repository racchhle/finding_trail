//go:build integration

package workspace

import (
	"context"
	"net/netip"
	"slices"
	"testing"
)

func TestInventoryDNSResolution(t *testing.T) {
	s, r := testServer(t)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "DNS fixture"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	host := "service.example.test"
	input := map[string]any{"hostname": host, "environment": "staging"}
	original := lookupInventoryIP
	defer func() { lookupInventoryIP = original }()
	var answers []netip.Addr
	var lookupErr error
	count := 0
	lookupInventoryIP = func(ctx context.Context, network, name string) ([]netip.Addr, error) {
		count++
		if network != "ip" || name != host+"." {
			t.Fatalf("unexpected lookup %s %s", network, name)
		}
		return answers, lookupErr
	}
	path := base + "/inventory/resolve"
	call(t, r, alice, "POST", path, input, 404)
	call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": host, "environment": "staging"}, 201)
	call(t, r, outsider, "POST", path, input, 404)
	if count != 0 {
		t.Fatal("lookup ran for an unknown or unauthorized hostname")
	}
	v4 := netip.MustParseAddr("192.0.2.1")
	v6 := netip.MustParseAddr("2001:db8::1")
	answers = []netip.Addr{v6, v4, v4}
	call(t, r, alice, "POST", path, input, 200)
	answers = []netip.Addr{v4, v6}
	call(t, r, alice, "POST", path, input, 200)
	answers = []netip.Addr{v6}
	call(t, r, alice, "POST", path, input, 200)
	lookupErr = context.DeadlineExceeded
	call(t, r, alice, "POST", path, input, 502)
	rows := call(t, r, alice, "GET", base+"/inventory/history?environment=staging&value="+host, nil, 200)["items"].([]any)
	if len(rows) != 2 {
		t.Fatalf("want two DNS snapshots, got %v", rows)
	}
	for i, want := range [][]any{{v6.String()}, {v4.String(), v6.String()}} {
		row := rows[i].(map[string]any)
		if !slices.Equal(row["ips"].([]any), want) || row["firstSeen"] == nil || row["lastSeen"] == nil {
			t.Fatalf("unexpected DNS snapshot %v", row)
		}
	}
}

func TestInventoryImportHistory(t *testing.T) {
	s, r := testServer(t)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Inventory fixture"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	host := "api.example.test"
	input := map[string]any{"environment": "test", "text": host + " 192.0.2.1"}
	for i := range 3 {
		if i == 2 {
			input["text"] = host + " 192.0.2.2"
		}
		preview := call(t, r, alice, "POST", base+"/inventory/preview", input, 200)["items"].([]any)[0].(map[string]any)
		input["versions"] = map[string]any{host: preview["version"]}
		call(t, r, alice, "POST", base+"/inventory/import", input, 200)
	}
	call(t, r, alice, "POST", base+"/inventory/import", input, 409)
	items := call(t, r, alice, "GET", base+"/inventory/history?value="+host+"&environment=test", nil, 200)["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected two DNS snapshots: %v", items)
	}
	found := call(t, r, alice, "GET", base+"/inventory?q=api.example&status=found", nil, 200)["items"].([]any)
	if len(found) != 1 || found[0].(map[string]any)["asset"] != nil {
		t.Fatalf("unexpected scope: %v", found)
	}
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "subdomain", "value": host, "environment": "test"}, 201)["id"].(string)
	rows := call(t, r, alice, "GET", base+"/assets/"+asset+"/map", nil, 200)["items"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["ip"] != "192.0.2.2" {
		t.Fatalf("wrong map: %v", rows)
	}
	other := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": "other.example.test", "environment": "test"}, 201)["id"].(string)
	for _, id := range []string{asset, other} {
		_, err := s.DB.Exec(context.Background(), "INSERT INTO findings(project_id,asset_id,title,severity,status) VALUES($1,$2,'Fixture','info','draft')", project, id)
		if err != nil {
			t.Fatal(err)
		}
	}
	findings := call(t, r, alice, "GET", base+"/findings?assetId="+asset, nil, 200)["items"].([]any)
	if len(findings) != 1 || findings[0].(map[string]any)["assetId"] != asset {
		t.Fatalf("incorrect findings for selected asset: %v", findings)
	}
	job := call(t, r, alice, "POST", base+"/scans", map[string]any{"assetIds": []string{asset}, "profileId": scanProfile}, 202)["id"]
	scoped := call(t, r, alice, "GET", base+"/inventory?q=api.example&status=scope", nil, 200)["items"].([]any)
	if len(scoped) != 1 || scoped[0].(map[string]any)["scanId"] != job {
		t.Fatalf("incorrect scan link: %v", scoped)
	}
}
