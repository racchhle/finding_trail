//go:build integration

package workspace

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestCertificateInventory(t *testing.T) {
	s, r := testServer(t)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "CT fixture"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p)
	base := "/api/projects/" + p
	id := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": "fixture.test", "environment": "test"}, 201)["id"].(string)
	path := base + "/assets/" + id
	old := certificateHTTP
	defer func() { certificateHTTP = old }()
	certificateHTTP = &http.Client{Transport: chaosTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "crt.sh" || req.URL.Query().Get("q") != "%.fixture.test" || req.Header.Get("Authorization") != "" {
			t.Fatal("unexpected CT query")
		}
		payload := `[{"name_value":"leaf.branch.fixture.test\nLEAF.branch.fixture.test\n*.wild.fixture.test\nfixture.test\notherfixture.test"}]`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
	calls := 0
	state := &scanRunState{pages: &sync.Map{}, authorize: func(context.Context) error { calls++; return nil }}
	work := &scanWork{Project: p, Targets: []ScanTarget{{URL: "https://fixture.test", Asset: ScopeAsset{Environment: "test"}}, {URL: "https://fixture.test:8443", Asset: ScopeAsset{Environment: "test"}}}}
	if note := s.enrichScanInventory(context.Background(), work, state); calls != 1 || !strings.Contains(note, "1 subdomain baru") {
		t.Fatalf("unexpected certificate summary %s (%d calls)", note, calls)
	}
	call(t, r, outsider, "POST", path+"/certificates", nil, 404)
	for _, added := range []float64{0, 0} {
		got := call(t, r, alice, "POST", path+"/certificates", nil, 200)
		if got["added"] != added || got["total"] != float64(1) {
			t.Fatal(got)
		}
	}
	rows := call(t, r, alice, "GET", path+"/subdomains?parent=branch.fixture.test", nil, 200)["items"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["sources"].([]any)[0] != "crt.sh" {
		t.Fatal(rows)
	}
}
