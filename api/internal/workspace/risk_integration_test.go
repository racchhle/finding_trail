//go:build integration

package workspace

import (
	"context"
	"strings"
	"testing"
)

func TestRiskDashboardAndSourceRefresh(t *testing.T) {
	s, r := testServer(t)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Risk fixture"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	host := "portal.example.test"
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "subdomain", "value": host, "environment": "prod"}, 201)["id"].(string)
	call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "subdomain", "value": host, "environment": "staging"}, 201)
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": bob, "role": "developer"}, 201)
	call(t, r, bob, "GET", base+"/risk/environments", nil, 403)
	call(t, r, outsider, "GET", base+"/risk/details?environment=prod&metric=findings", nil, 404)
	for _, name := range []string{host, "other.example.test"} {
		call(t, r, alice, "POST", base+"/inventory/services", map[string]any{"hostname": name, "environment": "prod", "port": 443, "technologies": []string{"Vue", "vue"}, "observedAt": "2026-01-01T00:00:00Z"}, 200)
	}
	content := `{"site":[{"alerts":[{"pluginid":"10001","alert":"Review header","riskcode":"1","confidence":"1","instances":[{"uri":"https://portal.example.test/"}]}]}]}`
	req := map[string]any{"source": "zap", "content": content, "reviewed": true, "selections": []any{map[string]any{"line": 1, "assetId": asset, "severity": "high"}}}
	call(t, r, alice, "POST", base+"/imports", req, 201)
	load := func(metric string) []any {
		return call(t, r, alice, "GET", base+"/risk/details?environment=prod&metric="+metric, nil, 200)["items"].([]any)
	}
	if got := load("findings")[0].(map[string]any); got["score"] != float64(31) || got["confidence"] != "low" {
		t.Fatal(got)
	}
	req["content"] = strings.Replace(content, `"confidence":"1"`, `"confidence":"3"`, 1)
	req["refreshSource"] = true
	req["selections"] = []any{map[string]any{"line": 1, "assetId": asset, "severity": "info"}}
	call(t, r, alice, "POST", base+"/imports", req, 201)
	if got := load("findings")[0].(map[string]any); got["score"] != float64(33) || got["severity"] != "high" || got["confidence"] != "high" {
		t.Fatal(got)
	}
	envs := call(t, r, alice, "GET", base+"/risk/environments", nil, 200)["items"].([]any)
	prod := envs[0].(map[string]any)
	staging := envs[1].(map[string]any)
	if prod["subdomains"] != float64(1) || prod["ports"] != float64(1) || prod["technologies"] != float64(1) || prod["findings"] != float64(1) || staging["ports"] != float64(0) || staging["findings"] != float64(0) {
		t.Fatal(envs)
	}
	if len(load("ports")) != 2 || len(load("technologies")) != 2 {
		t.Fatal("missing asset detail")
	}
}
