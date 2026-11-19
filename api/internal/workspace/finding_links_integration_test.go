//go:build integration

package workspace

import (
	"context"
	"testing"
)

func TestFindingLinks(t *testing.T) {
	s, r := testServer(t)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Linked findings"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	asset := func(value string) string {
		return call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "environment": "test", "value": value}, 201)["id"].(string)
	}
	a, b := asset("one.example.test"), asset("two.example.test")
	input := map[string]any{"assetId": a, "title": "Fixture", "severity": "low"}
	create := func() string {
		return call(t, r, alice, "POST", base+"/findings", input, 201)["id"].(string)
	}
	f, g := create(), create()
	path := base + "/findings/" + f + "/links/"
	reverse := base + "/findings/" + g + "/links/findings"
	check := func(url string, size int) {
		t.Helper()
		if items := call(t, r, alice, "GET", url, nil, 200)["items"].([]any); len(items) != size {
			t.Fatalf("expected %d items at %s, got %v", size, url, items)
		}
	}
	check(path+"assets", 1)
	check(path+"assets?available=true", 1)
	call(t, r, alice, "PUT", path+"assets/"+b, nil, 200)
	check(path+"assets", 2)
	check(base+"/findings?assetId="+b, 1)
	check(base+"/assets/"+b+"/map", 1)
	call(t, r, alice, "PUT", path+"findings/"+g, nil, 200)
	call(t, r, alice, "PUT", reverse+"/"+f, nil, 409)
	call(t, r, alice, "PUT", path+"findings/"+f, nil, 409)
	check(reverse, 1)
	check(path+"findings?available=true", 0)
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": bob, "role": "developer"}, 201)
	if _, err := s.DB.Exec(context.Background(), "UPDATE findings SET assigned_to=$1,status='confirmed' WHERE id=$2", bob, g); err != nil {
		t.Fatal(err)
	}
	if items := call(t, r, bob, "GET", reverse, nil, 200)["items"].([]any); len(items) != 0 {
		t.Fatal("private draft exposed")
	}
	call(t, r, bob, "DELETE", reverse+"/"+f, nil, 403)
	call(t, r, alice, "DELETE", reverse+"/"+f, nil, 200)
	check(path+"findings", 0)
	call(t, r, alice, "DELETE", path+"assets/"+b, nil, 200)
	check(base+"/findings?assetId="+b, 0)
	call(t, r, alice, "PUT", path+"assets/"+b, nil, 200)
	input["assetId"] = b
	call(t, r, alice, "PUT", base+"/findings/"+f, input, 200)
	check(path+"assets", 1)
}
