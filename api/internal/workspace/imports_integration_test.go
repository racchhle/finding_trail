//go:build integration

package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func nucleiFixture() string {
	return strings.Join([]string{
		`{"template-id":"synthetic-sqli","type":"http","host":"https://shop.example.test","matched-at":"https://shop.example.test/api/products?token=privateQuery","info":{"name":"Synthetic SQL injection","severity":"high","description":"Authorization: Bearer privateHeader","remediation":"Use parameterized queries"},"request":"Cookie: rawCookie","response":"rawPrivateResponse","timestamp":"2026-11-11T00:00:00Z"}`,
		`{"template-id":"outside","type":"http","matched-at":"https://outside.example.test/api","info":{"name":"Outside scope","severity":"medium"}}`,
		`not JSON`,
		`{"template-id":"synthetic-sqli","type":"http","host":"https://shop.example.test","matched-at":"https://shop.example.test/api/products?token=privateQuery","info":{"name":"Synthetic SQL injection","severity":"high","description":"Authorization: Bearer privateHeader"},"timestamp":"2026-11-12T00:00:00Z"}`,
		`{"template-id":"unknown-rating","type":"http","matched-at":"https://shop.example.test/api/context","info":{"name":"Needs rating","severity":"unknown"}}`,
		`{"template-id":"second-result","type":"http","matched-at":"https://shop.example.test/api/orders","info":{"name":"Second result","severity":"medium"}}`,
	}, "\n")
}
func TestNucleiImportSelectionAndDedup(t *testing.T) {
	s, r := testServer(t)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Nuclei import test"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p)
	base := "/api/projects/" + p
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": bob, "role": "developer"}, 201)
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": "https://shop.example.test/api", "environment": "staging"}, 201)["id"].(string)
	content := nucleiFixture()
	preview := call(t, r, alice, "POST", base+"/imports/preview", map[string]any{"content": content}, 200)
	rows := preview["items"].([]any)
	if len(rows) != 6 {
		t.Fatalf("preview rows = %d", len(rows))
	}
	if len(rows[0].(map[string]any)["candidates"].([]any)) != 1 || len(rows[1].(map[string]any)["candidates"].([]any)) != 0 {
		t.Fatal("incorrect scope preview")
	}
	if rows[2].(map[string]any)["error"] == "" || rows[3].(map[string]any)["duplicateOfLine"] != float64(1) || rows[4].(map[string]any)["severity"] != "" {
		t.Fatal("preview failed to flag malformed/duplicate/unknown rows")
	}
	var count int
	s.DB.QueryRow(context.Background(), "SELECT count(*) FROM findings WHERE project_id=$1", p).Scan(&count)
	if count != 0 {
		t.Fatal("preview persisted a draft")
	}
	call(t, r, bob, "POST", base+"/imports/preview", map[string]any{"content": content}, 403)
	call(t, r, outsider, "POST", base+"/imports/preview", map[string]any{"content": content}, 404)
	choose := func(line int, rating string) map[string]any {
		return map[string]any{"line": line, "assetId": asset, "severity": rating}
	}
	commit := func(who string, choices []map[string]any, status int) map[string]any {
		return call(t, r, who, "POST", base+"/imports", map[string]any{"content": content, "selections": choices, "reviewed": true}, status)
	}
	call(t, r, alice, "POST", base+"/imports", map[string]any{"content": content, "selections": []map[string]any{choose(1, "high")}, "reviewed": false}, 400)
	commit(bob, []map[string]any{choose(1, "high")}, 403)
	commit(outsider, []map[string]any{choose(1, "high")}, 404)
	commit(alice, []map[string]any{choose(1, "high"), choose(2, "medium")}, 400)
	commit(alice, []map[string]any{choose(3, "medium")}, 400)
	commit(alice, []map[string]any{choose(5, "")}, 400)
	s.DB.QueryRow(context.Background(), "SELECT count(*) FROM findings WHERE project_id=$1", p).Scan(&count)
	if count != 0 {
		t.Fatal("invalid selection partially created findings")
	}
	created := commit(alice, []map[string]any{choose(1, "high")}, 201)
	if created["created"] != float64(1) || created["skipped"] != float64(0) {
		t.Fatal("first selection not imported")
	}
	id := created["items"].([]any)[0].(map[string]any)["findingId"].(string)
	f := call(t, r, alice, "GET", base+"/findings/"+id, nil, 200)
	if f["source"] != "nuclei" || f["templateId"] != "synthetic-sqli" || f["sourceSeverity"] != "high" || f["status"] != "draft" || f["impact"] != "" || f["assignedTo"] != "" {
		t.Fatal("incorrect source or invented validation/assignment")
	}
	for _, key := range []string{"endpoint", "sourceEndpoint", "description"} {
		value, _ := f[key].(string)
		if strings.Contains(value, "privateQuery") || strings.Contains(value, "privateHeader") {
			t.Fatal("secret persisted in imported finding")
		}
	}
	s.DB.QueryRow(context.Background(), "SELECT count(*) FROM evidence WHERE finding_id=$1", id).Scan(&count)
	if count != 0 {
		t.Fatal("unreviewed raw evidence was imported")
	}
	edited := map[string]any{"assetId": asset, "title": "Reviewed title", "endpoint": "/api/reviewed", "description": "Pentester review", "impact": "Observed impact", "recommendation": "Fix", "assignedTo": "", "catalogId": "", "severity": "low", "ratingReason": "Lower impact observed"}
	call(t, r, alice, "PUT", base+"/findings/"+id, edited, 200)
	repeated := commit(alice, []map[string]any{choose(1, "high"), choose(4, "high")}, 201)
	if repeated["created"] != float64(0) || repeated["skipped"] != float64(2) {
		t.Fatal("same result created duplicate drafts")
	}
	f = call(t, r, alice, "GET", base+"/findings/"+id, nil, 200)
	if f["title"] != "Reviewed title" || f["severity"] != "low" || f["sourceSeverity"] != "high" || f["sourceEndpoint"] == "/api/reviewed" {
		t.Fatal("repeat import overwrote review or source provenance")
	}
	later := commit(alice, []map[string]any{choose(6, "medium"), choose(5, "low")}, 201)
	if later["created"] != float64(2) {
		t.Fatal("partial/unknown selections could not be imported later")
	}
	again := call(t, r, alice, "POST", base+"/imports/preview", map[string]any{"content": content}, 200)["items"].([]any)
	if again[0].(map[string]any)["existingFindingId"] != id {
		t.Fatal("existing result not visible in preview")
	}
	call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": "https://shop.example.test/api", "environment": "production"}, 201)
	ambiguous := call(t, r, alice, "POST", base+"/imports/preview", map[string]any{"content": content}, 200)["items"].([]any)
	if len(ambiguous[0].(map[string]any)["candidates"].([]any)) != 2 {
		t.Fatal("ambiguous environment was silently chosen")
	}
	invalid := choose(1, "high")
	invalid["assetId"] = "10000000-0000-4000-8000-000000000099"
	commit(alice, []map[string]any{invalid}, 400)
	call(t, r, bob, "GET", base+"/findings/"+id, nil, 404)
}
func TestNucleiConcurrentImportAndProjectIsolation(t *testing.T) {
	s, r := testServer(t)
	content := `{"template-id":"concurrent-test","type":"http","matched-at":"https://shop.example.test/api","info":{"name":"Synthetic","severity":"medium"}}`
	var firstHash string
	for iteration := 0; iteration < 2; iteration++ {
		p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Concurrent import test"}, 201)["id"].(string)
		defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p)
		base := "/api/projects/" + p
		asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": "https://shop.example.test/api", "environment": "staging"}, 201)["id"].(string)
		preview := call(t, r, alice, "POST", base+"/imports/preview", map[string]any{"content": content}, 200)
		hash := preview["fileHash"].(string)
		if iteration == 0 {
			firstHash = hash
		} else if firstHash != hash {
			t.Fatal("same file hash changed by project")
		}
		payload, _ := json.Marshal(map[string]any{"content": content, "selections": []map[string]any{{"line": 1, "assetId": asset, "severity": "medium"}}, "reviewed": true})
		responses := make(chan *httptest.ResponseRecorder, 2)
		var group sync.WaitGroup
		for request := 0; request < 2; request++ {
			group.Add(1)
			go func() {
				defer group.Done()
				req := httptest.NewRequest("POST", base+"/imports", bytes.NewReader(payload))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("X-Test-Subject", alice)
				res := httptest.NewRecorder()
				r.ServeHTTP(res, req)
				responses <- res
			}()
		}
		group.Wait()
		close(responses)
		totalCreated, totalSkipped := 0, 0
		for res := range responses {
			if res.Code != 201 {
				t.Fatalf("concurrent import = %d: %s", res.Code, res.Body.String())
			}
			var result struct {
				Created int `json:"created"`
				Skipped int `json:"skipped"`
			}
			if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			totalCreated += result.Created
			totalSkipped += result.Skipped
		}
		if totalCreated != 1 || totalSkipped != 1 {
			t.Fatalf("concurrency created=%d skipped=%d", totalCreated, totalSkipped)
		}
		var count int
		s.DB.QueryRow(context.Background(), "SELECT count(*) FROM findings WHERE project_id=$1", p).Scan(&count)
		if count != 1 {
			t.Fatal("duplicate or cross-project-deduplicated draft")
		}
	}
}
