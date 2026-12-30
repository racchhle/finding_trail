//go:build integration

package workspace

import (
	"context"
	"testing"
)

func TestImportedWebReportsReviewAndDedup(t *testing.T) {
	s, r := testServer(t)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Web report fixture"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": "report.example.test", "environment": "test"}, 201)["id"].(string)
	fixtures := map[string]string{
		"zap": `{"site":[{"alerts":[{"pluginid":"10021","alert":"Header observation","riskcode":"1","instances":[{"uri":"https://report.example.test/page?token=secret","method":"GET","param":"q"},{"uri":"https://outside.example.test/"}]}]}]}`,
		"dalfox": `{"meta":{"version":"fixture"}}
{"type":"R","severity":"Low","param":"q","method":"GET","data":"https://report.example.test/page?token=secret"}
{"type":"R","data":"https://outside.example.test/"}`,
		"sqlmap": "Target URL,Place,Parameter,Technique(s),Note(s)\nhttps://report.example.test/page?token=secret,GET,q,B,\nhttps://outside.example.test/,GET,q,B,",
	}
	for source, content := range fixtures {
		t.Run(source, func(t *testing.T) {
			req := map[string]any{"content": content, "source": source}
			rows := call(t, r, alice, "POST", base+"/imports/preview", req, 200)["items"].([]any)
			if len(rows) != 2 {
				t.Fatal(rows)
			}
			row := rows[0].(map[string]any)
			outside := rows[1].(map[string]any)
			if row["endpoint"] != "https://report.example.test/page" || len(row["candidates"].([]any)) != 1 || len(outside["candidates"].([]any)) != 0 {
				t.Fatal(rows)
			}
			selection := map[string]any{"assetId": asset, "severity": "low", "line": outside["line"]}
			req["selections"] = []any{selection}
			req["reviewed"] = true
			call(t, r, alice, "POST", base+"/imports", req, 400)
			selection["line"] = row["line"]
			req["reviewed"] = false
			call(t, r, alice, "POST", base+"/imports", req, 400)
			req["reviewed"] = true
			result := call(t, r, alice, "POST", base+"/imports", req, 201)
			id := result["items"].([]any)[0].(map[string]any)["findingId"].(string)
			finding := call(t, r, alice, "GET", base+"/findings/"+id, nil, 200)
			if finding["status"] != "draft" || finding["source"] != source || finding["severity"] != "low" {
				t.Fatal(finding)
			}
			if call(t, r, alice, "POST", base+"/imports", req, 201)["skipped"] != float64(1) {
				t.Fatal("duplicate import")
			}
		})
	}
}
