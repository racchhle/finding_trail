//go:build integration

package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReportAccessAndSelection(t *testing.T) {
	s, r, base, path := workflowFixture(t)
	id := strings.TrimPrefix(path, base+"/findings/")
	// A second draft must not be disclosed to the assigned developer or exported implicitly.
	f := call(t, r, alice, "GET", path, nil, 200)
	call(t, r, alice, "POST", base+"/findings", map[string]any{"assetId": f["assetId"], "title": "TEMUAN_TIDAK_DIPILIH", "severity": "low", "ratingReason": "Synthetic"}, 201)
	pt := call(t, r, alice, "GET", base+"/summary", nil, 200)
	dev := call(t, r, bob, "GET", base+"/summary", nil, 200)
	other := call(t, r, outsider, "GET", base+"/summary", nil, 200)
	if pt["total"] != float64(2) || dev["total"] != float64(1) || other["total"] != float64(0) {
		t.Fatal("summary leaks or omits findings")
	}
	if dev["coverage"] != nil || pt["coverage"] == nil {
		t.Fatal("scan coverage must only be visible to the project pentester")
	}
	call(t, r, bob, "POST", base+"/reports/pdf", map[string]any{}, 403)
	call(t, r, alice, "POST", base+"/reports/pdf", map[string]any{"findingIds": []string{id}, "reviewed": false}, 400)
	evidence := call(t, r, alice, "GET", path+"/report-evidence", nil, 200)["items"].([]any)
	e := evidence[0].(map[string]any)
	if _, ok := e["text"]; ok {
		t.Fatal("selector discloses evidence contents")
	}
	eid := e["id"].(string)
	call(t, r, alice, "POST", base+"/reports/pdf", map[string]any{"findingIds": []string{}, "evidenceIds": []string{eid}, "reviewed": true}, 404)
	call(t, r, alice, "POST", base+"/reports/pdf", map[string]any{"findingIds": []string{id, id}, "reviewed": true}, 400)
	// Real records in another project must be rejected even when the requester is a pentester of both.
	_, otherRouter, otherBase, otherPath := workflowFixture(t)
	foreignID := strings.TrimPrefix(otherPath, otherBase+"/findings/")
	foreignEvidence := call(t, otherRouter, alice, "GET", otherPath+"/report-evidence", nil, 200)["items"].([]any)[0].(map[string]any)["id"].(string)
	call(t, r, alice, "POST", base+"/reports/pdf", map[string]any{"findingIds": []string{foreignID}, "reviewed": true}, 404)
	call(t, r, alice, "POST", base+"/reports/pdf", map[string]any{"findingIds": []string{id}, "evidenceIds": []string{foreignEvidence}, "reviewed": true}, 404)
	// Export load must be bounded across concurrent requests.
	s.reportSlots <- struct{}{}
	s.reportSlots <- struct{}{}
	call(t, r, alice, "POST", base+"/reports/pdf", map[string]any{"findingIds": []string{id}, "reviewed": true}, 429)
	<-s.reportSlots
	<-s.reportSlots
	// Capture the snapshot directly to prove unselected evidence cannot reach the renderer.
	ctx := context.Background()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	doc, err := loadReport(ctx, tx, strings.TrimPrefix(base, "/api/projects/"), alice, reportInput{FindingIDs: []string{id}, Reviewed: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Findings) != 1 || len(doc.Findings[0].Evidence) != 0 {
		t.Fatal("implicit evidence inclusion")
	}
	payload, _ := json.Marshal(map[string]any{"findingIds": []string{id}, "evidenceIds": []string{eid}, "reviewed": true})
	req := httptest.NewRequest("POST", base+"/reports/pdf", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-Subject", alice)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("PDF export failed: %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("report must not be cached")
	}
}

func TestReportScopeOnlyAndTextBudget(t *testing.T) {
	s, r, base, path := workflowFixture(t)
	f := call(t, r, alice, "GET", path, nil, 200)
	draft := call(t, r, alice, "POST", base+"/findings", map[string]any{"assetId": f["assetId"], "title": "Budget test", "severity": "low"}, 201)["id"].(string)
	var ids []string
	for i := 0; i < 7; i++ {
		ids = append(ids, call(t, r, alice, "POST", base+"/findings/"+draft+"/evidence", map[string]any{"kind": "note", "title": "Large synthetic note", "text": strings.Repeat("x", 62000), "reviewed": true}, 201)["id"].(string))
	}
	call(t, r, alice, "POST", base+"/reports/pdf", map[string]any{"findingIds": []string{draft}, "evidenceIds": ids, "reviewed": true}, 413)
	payload := []byte(`{"findingIds":[],"evidenceIds":[],"reviewed":true}`)
	req := httptest.NewRequest("POST", base+"/reports/pdf", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-Subject", alice)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF-")) {
		t.Fatal("scope-only report must work")
	}
	call(t, r, alice, "POST", base+"/findings/"+draft+"/validations", map[string]any{"decision": "false_positive", "note": "Synthetic negative result"}, 201)
	summary := call(t, r, alice, "GET", base+"/summary", nil, 200)
	if summary["byStatus"].(map[string]any)["false_positive"] != float64(1) {
		t.Fatal("false positive status missing")
	}
	if _, exists := summary["bySeverity"].(map[string]any)["low"]; exists {
		t.Fatal("false positive inflates severity counts")
	}
	// Recheck membership inside snapshot loading, independently of middleware.
	tx, err := s.DB.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = loadReport(context.Background(), tx, strings.TrimPrefix(base, "/api/projects/"), bob, reportInput{}); err != errReportSelection {
		t.Fatal("snapshot loader accepted developer")
	}
}
