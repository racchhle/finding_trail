//go:build integration

package workspace

import (
	"context"
	"testing"
)

func TestPortReportsInventory(t *testing.T) {
	s, r := testServer(t)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Port report fixture"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p)
	base := "/api/projects/" + p + "/inventory"
	report := map[string]any{"environment": "test", "source": "Naabu", "content": `{"host":"web.example.test","ip":"192.0.2.1","port":443,"timestamp":"2026-01-01T00:00:00Z"}`}
	call(t, r, outsider, "POST", base+"/port-reports", report, 404)
	call(t, r, alice, "POST", base+"/port-reports", report, 200)
	call(t, r, alice, "POST", base+"/services", map[string]any{"environment": "test", "hostname": "web.example.test", "source": "httpx", "port": 443, "status": 200, "title": "Portal", "technologies": []string{"Vue"}, "observedAt": "2026-01-02T00:00:00Z"}, 200)
	report["source"] = "Nmap"
	report["content"] = `<nmaprun start="1767225600"><host><address addrtype="ipv4" addr="192.0.2.1"/><hostnames><hostname name="web.example.test"/></hostnames><ports><port portid="443" protocol="tcp"><state state="open"/><service name="https"/></port><port portid="443" protocol="udp"><state state="open"/></port><port portid="80" protocol="tcp"><state state="closed"/></port></ports></host></nmaprun>`
	for range 2 {
		if got := call(t, r, alice, "POST", base+"/port-reports", report, 200)["saved"]; got != float64(2) {
			t.Fatal(got)
		}
	}
	items := call(t, r, alice, "GET", base+"?q=web.example.test", nil, 200)["items"].([]any)
	services := items[0].(map[string]any)["services"].([]any)
	if len(services) != 4 {
		t.Fatalf("want four source observations: %v", services)
	}
	found := map[string]bool{}
	for _, item := range services {
		row := item.(map[string]any)
		source := row["source"].(string)
		if source == "httpx" && (row["title"] != "Portal" || row["status"] != float64(200)) {
			t.Fatal(row)
		}
		if source == "Nmap" && row["protocol"] == "tcp" && row["service"] != "https" {
			t.Fatal(row)
		}
		found[source] = true
	}
	if len(found) != 3 {
		t.Fatal(found)
	}
}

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
