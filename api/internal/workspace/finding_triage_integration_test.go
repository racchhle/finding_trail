//go:build integration

package workspace

import (
	"context"
	"testing"
)

func TestAutomaticFindingFollowUp(t *testing.T) {
	s, r := testServer(t)
	ctx := context.Background()
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Follow-up fixture"}, 201)["id"].(string)
	defer s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": "triage.example.test", "environment": "prod"}, 201)["id"].(string)
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": bob, "role": "developer"}, 201)
	settings := base + "/assets/" + asset + "/triage"
	policy := map[string]any{"criticality": "critical", "exposure": "public", "owner": outsider, "version": 0}
	call(t, r, bob, "PUT", settings, policy, 403)
	call(t, r, outsider, "GET", settings, nil, 404)
	call(t, r, alice, "PUT", settings, policy, 400)
	policy["owner"] = bob
	call(t, r, alice, "PUT", settings, policy, 200)
	call(t, r, alice, "PUT", settings, policy, 409)

	newFinding := func(title, assignee string) string {
		t.Helper()
		input := map[string]any{"assetId": asset, "title": title, "severity": "medium", "description": "Observed condition",
			"impact": "Observed impact", "recommendation": "Restrict exposure", "ratingReason": "Evidence supports medium", "assignedTo": assignee}
		return base + "/findings/" + call(t, r, alice, "POST", base+"/findings", input, 201)["id"].(string)
	}
	path := newFinding("Automatic routing", "")
	call(t, r, alice, "POST", path+"/evidence", map[string]any{"kind": "note", "title": "Reviewed finding", "text": "Synthetic evidence", "reviewed": true}, 201)
	draft := call(t, r, alice, "GET", path, nil, 200)
	triage := draft["triage"].(map[string]any)
	if triage["priority"] != float64(2) || triage["score"] != float64(33) || triage["reviewedEvidence"] != true || draft["followUpDueAt"] != nil {
		t.Fatalf("unexpected draft priority: %v", draft)
	}
	call(t, r, bob, "GET", path, nil, 404)
	confirmation := map[string]any{"decision": "confirmed", "note": "Evidence verified"}
	call(t, r, alice, "POST", path+"/validations", confirmation, 201)
	call(t, r, alice, "POST", path+"/validations", confirmation, 409)
	confirmed := call(t, r, bob, "GET", path, nil, 200)
	if confirmed["assignedTo"] != bob || confirmed["followUpDueAt"] == nil || confirmed["status"] != "confirmed" {
		t.Fatalf("automatic follow-up missing: %v", confirmed)
	}
	activity := call(t, r, bob, "GET", path+"/activity", nil, 200)["items"].([]any)
	if len(activity) != 1 || activity[0].(map[string]any)["kind"] != "assignment" {
		t.Fatalf("automatic assignment was not recorded once: %v", activity)
	}
	id := confirmed["id"].(string)
	var correctDeadline bool
	err := s.DB.QueryRow(ctx, "SELECT f.follow_up_due_at=v.created_at+interval '72 hours' FROM findings f JOIN validations v ON v.finding_id=f.id WHERE f.id=$1 AND v.decision='confirmed'", id).Scan(&correctDeadline)
	if err != nil || !correctDeadline {
		t.Fatalf("incorrect deadline: %t, %v", correctDeadline, err)
	}

	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": outsider, "role": "developer"}, 201)
	manual := newFinding("Manual routing", outsider)
	call(t, r, alice, "POST", manual+"/validations", confirmation, 201)
	if got := call(t, r, outsider, "GET", manual, nil, 200); got["assignedTo"] != outsider {
		t.Fatalf("manual assignment overwritten: %v", got)
	}
	rejected := newFinding("Rejected candidate", "")
	call(t, r, alice, "POST", rejected+"/validations", map[string]any{"decision": "false_positive", "note": "Evidence ruled out impact"}, 201)
	if got := call(t, r, alice, "GET", rejected, nil, 200); got["followUpDueAt"] != nil || got["triage"] != nil || got["assignedTo"] != "" {
		t.Fatalf("rejected candidate was routed: %v", got)
	}

	if _, err = s.DB.Exec(ctx, "UPDATE findings SET follow_up_due_at=now()-interval '1 minute' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{alice, bob} {
		items := call(t, r, user, "GET", base+"/findings?view=overdue", nil, 200)["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["id"] != id || items[0].(map[string]any)["followUpOverdue"] != true {
			t.Fatalf("unexpected overdue queue: %v", items)
		}
	}
	if items := call(t, r, outsider, "GET", base+"/findings?view=overdue", nil, 200)["items"].([]any); len(items) != 0 {
		t.Fatalf("developer received another assignee's queue: %v", items)
	}
	priority := call(t, r, alice, "GET", base+"/findings?view=priority", nil, 200)["items"].([]any)
	if len(priority) != 2 || priority[0].(map[string]any)["id"] != id {
		t.Fatalf("unexpected ranked queue: %v", priority)
	}
}
