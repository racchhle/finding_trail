//go:build integration

package workspace

import (
	"context"
	"strings"
	"testing"
)

func TestGarakImportDraft(t *testing.T) {
	s, router := testServer(t)
	project := call(t, router, alice, "POST", "/api/projects", map[string]any{"name": "Garak import test"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	asset := call(t, router, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": "https://models.example.test/api", "environment": "staging"}, 201)["id"].(string)
	const report = `{"entry_type":"attempt","prompt":"raw prompt","outputs":["raw response"]}
{"entry_type":"eval","probe":"example.Probe","detector":"example.Detector","passed":2,"total_evaluated":3}`
	input := map[string]any{"source": "garak", "endpoint": "https://models.example.test/api/chat", "content": report}
	preview := call(t, router, alice, "POST", base+"/imports/preview", input, 200)
	row := preview["items"].([]any)[0].(map[string]any)
	if row["line"] != float64(2) || len(row["candidates"].([]any)) != 1 || row["severity"] != "" {
		t.Fatalf("unexpected preview: %v", row)
	}
	input["selections"] = []map[string]any{{"line": 2, "assetId": asset, "severity": "medium"}}
	input["reviewed"] = true
	input["endpoint"] = "https://models.example.test/outside"
	call(t, router, alice, "POST", base+"/imports", input, 400)
	input["endpoint"] = "https://models.example.test/api/chat"
	created := call(t, router, alice, "POST", base+"/imports", input, 201)
	id := created["items"].([]any)[0].(map[string]any)["findingId"].(string)
	finding := call(t, router, alice, "GET", base+"/findings/"+id, nil, 200)
	if finding["source"] != "garak" || finding["status"] != "draft" || finding["severity"] != "medium" || strings.Contains(finding["description"].(string), "raw") {
		t.Fatalf("unexpected finding: %v", finding)
	}
	duplicate := call(t, router, alice, "POST", base+"/imports", input, 201)
	if duplicate["skipped"] != float64(1) || duplicate["items"].([]any)[0].(map[string]any)["findingId"] != id {
		t.Fatalf("re-import did not reuse the draft: %v", duplicate)
	}
}
