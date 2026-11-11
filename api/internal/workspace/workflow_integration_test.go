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

	"github.com/gin-gonic/gin"
)

func workflowFixture(t *testing.T) (*Server, *gin.Engine, string, string) {
	t.Helper()
	s, r := testServer(t)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Synthetic M4 workflow"}, 201)["id"].(string)
	t.Cleanup(func() {
		if _, err := s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p); err != nil {
			t.Error(err)
		}
	})
	base := "/api/projects/" + p
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": bob, "role": "developer"}, 201)
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": outsider, "role": "developer"}, 201)
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": "example.test", "environment": "test"}, 201)["id"].(string)
	input := map[string]any{"assetId": asset, "title": "Synthetic remediation finding", "description": "Observed condition", "impact": "Observed impact", "recommendation": "Use safe handling", "assignedTo": bob, "severity": "high", "ratingReason": "Observed sensitive synthetic data exposure"}
	id := call(t, r, alice, "POST", base+"/findings", input, 201)["id"].(string)
	path := base + "/findings/" + id
	call(t, r, alice, "POST", path+"/evidence", map[string]any{"kind": "note", "title": "Synthetic evidence", "text": "Synthetic verified request/response", "reviewed": true}, 201)
	call(t, r, alice, "POST", path+"/validations", map[string]any{"decision": "confirmed", "note": "Impact confirmed"}, 201)
	return s, r, base, path
}
func version(t *testing.T, r *gin.Engine, path string) int {
	t.Helper()
	f := call(t, r, alice, "GET", path, nil, 200)
	v, ok := f["workflowVersion"].(float64)
	if !ok {
		t.Fatal("finding has no workflowVersion")
	}
	return int(v)
}
func mutateWorkflow(t *testing.T, r *gin.Engine, who, method, path, suffix string, input map[string]any, status int) map[string]any {
	t.Helper()
	input["expectedVersion"] = version(t, r, path)
	return call(t, r, who, method, path+suffix, input, status)
}
func TestRemediationFailThenPass(t *testing.T) {
	s, r, base, path := workflowFixture(t)
	mutateWorkflow(t, r, alice, "PUT", path, "/retest-criteria", map[string]any{"criteria": "Original payload no longer exposes synthetic data. token=criteriaSecret"}, 201)
	mutateWorkflow(t, r, alice, "POST", path, "/remediations", map[string]any{"note": "not a developer"}, 403)
	mutateWorkflow(t, r, bob, "POST", path, "/remediations", map[string]any{"note": "Fix 1 deployed. Authorization: Bearer ignoredLine\nCookie: fixSecret", "reference": "PR 1?api_key=referenceSecret"}, 201)
	f := call(t, r, bob, "GET", path, nil, 200)
	if f["status"] != "in_progress" {
		t.Fatal("developer note did not start remediation")
	}
	mutateWorkflow(t, r, bob, "POST", path, "/retest-requests", map[string]any{"note": "Check fix 1", "criteriaAccepted": false}, 400)
	first := mutateWorkflow(t, r, bob, "POST", path, "/retest-requests", map[string]any{"note": "Check fix 1", "criteriaAccepted": true}, 201)
	request1 := first["id"].(string)
	mutateWorkflow(t, r, alice, "PUT", path, "/retest-criteria", map[string]any{"criteria": "cannot change pending criteria"}, 409)
	mutateWorkflow(t, r, alice, "PUT", path, "/assignment", map[string]any{"assignedTo": outsider, "note": "cannot reassign pending"}, 409)
	mutateWorkflow(t, r, bob, "POST", path, "/remediations", map[string]any{"note": "cannot alter pending test"}, 409)
	mutateWorkflow(t, r, bob, "POST", path, "/retests", map[string]any{"requestId": request1, "outcome": "passed", "note": "cannot self-approve"}, 403)
	mutateWorkflow(t, r, alice, "POST", path, "/retests", map[string]any{"requestId": request1, "outcome": "failed", "note": "Original payload still exposes synthetic data"}, 201)
	f = call(t, r, bob, "GET", path, nil, 200)
	if f["status"] != "in_progress" || f["activeRetestId"] != "" {
		t.Fatal("failed retest did not return to developer")
	}
	mutateWorkflow(t, r, bob, "POST", path, "/retest-requests", map[string]any{"note": "reusing old fix", "criteriaAccepted": true}, 409)
	mutateWorkflow(t, r, alice, "PUT", path, "/retest-criteria", map[string]any{"criteria": "Original payload and regression payload both return no sensitive data"}, 201)
	mutateWorkflow(t, r, bob, "POST", path, "/remediations", map[string]any{"note": "Fix 2 covers original and regression payload", "reference": "PR 2"}, 201)
	second := mutateWorkflow(t, r, bob, "POST", path, "/retest-requests", map[string]any{"note": "Check fix 2", "criteriaAccepted": true}, 201)
	request2 := second["id"].(string)
	mutateWorkflow(t, r, alice, "POST", path, "/retests", map[string]any{"requestId": request1, "outcome": "passed", "note": "stale request must not close current round"}, 409)
	mutateWorkflow(t, r, alice, "POST", path, "/retests", map[string]any{"requestId": request2, "outcome": "passed", "note": "Both criteria satisfied; no synthetic data exposed"}, 201)
	f = call(t, r, bob, "GET", path, nil, 200)
	if f["status"] != "closed" || f["closedAt"] == nil || f["activeRetestId"] != "" {
		t.Fatal("passed retest did not close finding")
	}
	mutateWorkflow(t, r, bob, "POST", path, "/remediations", map[string]any{"note": "closed findings are immutable"}, 409)
	mutateWorkflow(t, r, alice, "PUT", path, "/assignment", map[string]any{"assignedTo": outsider}, 409)
	activity := call(t, r, bob, "GET", path+"/activity", nil, 200)["items"].([]any)
	verdicts := map[string]string{}
	requests := 0
	fixes := 0
	for _, raw := range activity {
		item := raw.(map[string]any)
		kind := item["kind"].(string)
		if kind == "retest_failed" || kind == "retest_passed" {
			verdicts[kind] = item["criteria"].(string)
		}
		if kind == "retest_requested" {
			requests++
		}
		if kind == "remediation" {
			fixes++
		}
		encoded, _ := json.Marshal(item)
		for _, secret := range []string{"criteriaSecret", "fixSecret", "referenceSecret"} {
			if strings.Contains(string(encoded), secret) {
				t.Fatal("workflow secret stored in activity")
			}
		}
	}
	if len(verdicts) != 2 || requests != 2 || fixes != 2 || verdicts["retest_failed"] == verdicts["retest_passed"] {
		t.Fatal("both cycles and their criteria snapshots were not preserved")
	}
	call(t, r, outsider, "GET", path+"/activity", nil, 404)
	// M4 must not alter reviewed evidence or source provenance.
	var evidence int
	if err := s.DB.QueryRow(context.Background(), "SELECT count(*) FROM evidence WHERE finding_id=$1", f["id"]).Scan(&evidence); err != nil || evidence != 1 {
		t.Fatal("workflow changed existing evidence")
	}
	call(t, r, outsider, "GET", base+"/findings/00000000-0000-4000-8000-000000000001/activity", nil, 404)
}
func TestWorkflowAssignmentAndVersionGuards(t *testing.T) {
	_, r, _, path := workflowFixture(t)
	call(t, r, alice, "PUT", path+"/retest-criteria", map[string]any{"criteria": "missing version"}, 400)
	mutateWorkflow(t, r, bob, "PUT", path, "/retest-criteria", map[string]any{"criteria": "developer cannot set criteria"}, 403)
	mutateWorkflow(t, r, bob, "POST", path, "/remediations", map[string]any{"note": "Fix before criteria"}, 201)
	mutateWorkflow(t, r, bob, "POST", path, "/retest-requests", map[string]any{"note": "criteria missing", "criteriaAccepted": true}, 409)
	mutateWorkflow(t, r, alice, "PUT", path, "/assignment", map[string]any{"assignedTo": alice}, 400)
	mutateWorkflow(t, r, alice, "PUT", path, "/assignment", map[string]any{"assignedTo": outsider, "note": "Reassign implementation ownership"}, 201)
	call(t, r, bob, "GET", path, nil, 404)
	call(t, r, bob, "POST", path+"/remediations", map[string]any{"expectedVersion": version(t, r, path), "note": "former assignee"}, 404)
	mutateWorkflow(t, r, alice, "PUT", path, "/retest-criteria", map[string]any{"criteria": "No synthetic data exposed"}, 201)
	mutateWorkflow(t, r, outsider, "POST", path, "/retest-requests", map[string]any{"note": "new assignee has no fix yet", "criteriaAccepted": true}, 409)
	old := version(t, r, path)
	mutateWorkflow(t, r, outsider, "POST", path, "/remediations", map[string]any{"note": "Current assignee remediation"}, 201)
	call(t, r, outsider, "POST", path+"/retest-requests", map[string]any{"expectedVersion": old, "note": "stale version", "criteriaAccepted": true}, 409)
	call(t, r, outsider, "POST", path+"/remediations", map[string]any{"expectedVersion": version(t, r, path), "note": "forged status", "status": "closed"}, 400)
}
func TestConcurrentRetestVerdict(t *testing.T) {
	s, r, _, path := workflowFixture(t)
	mutateWorkflow(t, r, alice, "PUT", path, "/retest-criteria", map[string]any{"criteria": "No sensitive response"}, 201)
	mutateWorkflow(t, r, bob, "POST", path, "/remediations", map[string]any{"note": "Fix deployed"}, 201)
	requested := mutateWorkflow(t, r, bob, "POST", path, "/retest-requests", map[string]any{"note": "Ready", "criteriaAccepted": true}, 201)
	requestID := requested["id"].(string)
	payload, _ := json.Marshal(map[string]any{"expectedVersion": version(t, r, path), "requestId": requestID, "outcome": "passed", "note": "Criteria satisfied"})
	responses := make(chan *httptest.ResponseRecorder, 2)
	var group sync.WaitGroup
	for i := 0; i < 2; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			req := httptest.NewRequest("POST", path+"/retests", bytes.NewReader(payload))
			req.Header.Set("X-Test-Subject", alice)
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()
			r.ServeHTTP(res, req)
			responses <- res
		}()
	}
	group.Wait()
	close(responses)
	success, conflict := 0, 0
	for res := range responses {
		switch res.Code {
		case 201:
			success++
		case 409:
			conflict++
		default:
			t.Fatalf("concurrent verdict status %d: %s", res.Code, res.Body.String())
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("concurrent verdict was not serialized")
	}
	var count int
	if err := s.DB.QueryRow(context.Background(), "SELECT count(*) FROM finding_events WHERE request_id=$1", requestID).Scan(&count); err != nil || count != 1 {
		t.Fatal("more than one verdict stored")
	}
}

func TestWorkflowDraftFalsePositiveAndProjectBoundaries(t *testing.T) {
	s, r, base, path := workflowFixture(t)
	confirmed := call(t, r, alice, "GET", path, nil, 200)
	draftID := call(t, r, alice, "POST", base+"/findings", map[string]any{"assetId": confirmed["assetId"], "title": "Synthetic terminal checks", "severity": "medium", "assignedTo": bob}, 201)["id"].(string)
	draft := base + "/findings/" + draftID
	mutateWorkflow(t, r, alice, "PUT", draft, "/retest-criteria", map[string]any{"criteria": "Draft cannot enter M4"}, 409)
	call(t, r, bob, "POST", draft+"/remediations", map[string]any{"expectedVersion": 0, "note": "draft not assigned for implementation"}, 404)
	call(t, r, alice, "POST", draft+"/validations", map[string]any{"decision": "false_positive", "note": "Synthetic false positive"}, 201)
	mutateWorkflow(t, r, alice, "PUT", draft, "/retest-criteria", map[string]any{"criteria": "False positive is terminal"}, 409)
	mutateWorkflow(t, r, bob, "POST", draft, "/remediations", map[string]any{"note": "False positive is terminal"}, 409)
	mutateWorkflow(t, r, alice, "POST", path, "/retests", map[string]any{"requestId": "10000000-0000-4000-8000-000000000099", "outcome": "passed", "note": "No request is pending"}, 409)
	mutateWorkflow(t, r, bob, "POST", path, "/remediations", map[string]any{"note": "bad\x00note"}, 400)
	activity := call(t, r, alice, "GET", path+"/activity", nil, 200)["items"].([]any)
	if len(activity) != 0 {
		t.Fatal("rejected action created history")
	}
	other := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "M4 other project"}, 201)["id"].(string)
	t.Cleanup(func() {
		if _, err := s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", other); err != nil {
			t.Error(err)
		}
	})
	foreign := "/api/projects/" + other + "/findings/" + confirmed["id"].(string)
	call(t, r, alice, "GET", foreign+"/activity", nil, 404)
	call(t, r, alice, "PUT", foreign+"/assignment", map[string]any{"expectedVersion": version(t, r, path), "assignedTo": bob}, 404)
}
