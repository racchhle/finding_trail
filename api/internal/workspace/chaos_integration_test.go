//go:build integration

package workspace

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type chaosTransport func(*http.Request) (*http.Response, error)

func (f chaosTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestChaosInventory(t *testing.T) {
	s, r := testServer(t)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Chaos fixture"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	id := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": "fixture.test", "environment": "test"}, 201)["id"].(string)
	path := base + "/assets/" + id
	t.Setenv("PDCP_API_KEY", "")
	call(t, r, alice, "POST", path+"/chaos", nil, 503)
	t.Setenv("PDCP_API_KEY", "test-token")
	call(t, r, outsider, "POST", path+"/chaos", nil, 404)
	old := chaosHTTP
	defer func() { chaosHTTP = old }()
	status := 200
	payload := `{"domain":"fixture.test","subdomains":["api","API","visualize.explorer.rhodes","*","../bad"]}`
	chaosHTTP = &http.Client{Transport: chaosTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://dns.projectdiscovery.io/dns/fixture.test/subdomains" || req.Header.Get("Authorization") != "test-token" {
			t.Fatal("unexpected upstream request")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
	for _, added := range []float64{2, 0} {
		got := call(t, r, alice, "POST", path+"/chaos", nil, 200)
		if got["added"] != added || got["total"] != float64(2) {
			t.Fatal(got)
		}
	}
	for _, url := range []string{path + "/map", base + "/inventory?status=found"} {
		if items := call(t, r, alice, "GET", url, nil, 200)["items"].([]any); len(items) != 2 {
			t.Fatal(items)
		}
	}
	children := func(parent string) []any {
		return call(t, r, alice, "GET", path+"/subdomains?parent="+parent, nil, 200)["items"].([]any)
	}
	root := children("fixture.test")
	if len(root) != 2 || root[1].(map[string]any)["hostname"] != "rhodes.fixture.test" {
		t.Fatal(root)
	}
	for _, parent := range []string{"rhodes.fixture.test", "explorer.rhodes.fixture.test"} {
		items := children(parent)
		if len(items) != 1 {
			t.Fatal(items)
		}
		row := items[0].(map[string]any)
		if parent == "rhodes.fixture.test" {
			if row["hostname"] != "explorer.rhodes.fixture.test" || row["hasChildren"] != true || len(row["sources"].([]any)) != 0 {
				t.Fatal(row)
			}
		} else if row["hostname"] != "visualize.explorer.rhodes.fixture.test" || row["hasChildren"] != false || row["sources"].([]any)[0] != "Chaos" {
			t.Fatal(row)
		}
	}
	if len(children("other.test")) != 0 {
		t.Fatal("unexpected external branch")
	}
	payload = `{"domain":"wrong.test","subdomains":[]}`
	call(t, r, alice, "POST", path+"/chaos", nil, 502)
	status = 429
	call(t, r, alice, "POST", path+"/chaos", nil, 429)
	for code, want := range map[int]string{401: "HTTP 401", 403: "HTTP 403", 503: "HTTP 503"} {
		status = code
		got := call(t, r, alice, "POST", path+"/chaos", nil, 502)
		if message, _ := got["error"].(string); !strings.Contains(message, want) {
			t.Fatalf("missing upstream diagnostic for %d: %v", code, got)
		}
	}
}
