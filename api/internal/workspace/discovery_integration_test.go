//go:build integration

package workspace

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestPassiveInventorySources(t *testing.T) {
	s, r := testServer(t)
	ctx := context.Background()
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Passive fixture"}, 201)["id"].(string)
	defer s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": "passive-fixture.test", "environment": "test"}, 201)["id"].(string)
	dir := t.TempDir()
	bin := filepath.Join(dir, "subfinder")
	if err := os.WriteFile(bin, []byte(`#!/bin/sh
echo '{"host":"leaf.passive-fixture.test","sources":["fixture"]}'
echo '{"host":"otherpassive-fixture.test","sources":["fixture"]}'
`), 0700); err != nil {
		t.Fatal(err)
	}
	old := subfinderBinary
	subfinderBinary = bin
	defer func() { subfinderBinary = old }()
	path := base + "/assets/" + asset + "/subfinder"
	call(t, r, outsider, "POST", path, nil, 404)
	oldClient := certificateHTTP
	defer func() { certificateHTTP = oldClient }()
	work := &scanWork{Project: project, Targets: []ScanTarget{{URL: "https://passive-fixture.test", Asset: ScopeAsset{Environment: "test"}}}}
	state := &scanRunState{pages: &sync.Map{}, authorize: func(context.Context) error { return nil }}
	for _, tc := range []struct {
		status int
		body, certificateNote, subfinderNote string
	}{
		{200, `[{"name_value":"leaf.passive-fixture.test"}]`, "1 subdomain baru", "1 subdomain baru"},
		{200, "[]", "0 subdomain baru", "0 subdomain baru"},
		{404, "[]", "HTTP 404", "0 subdomain baru"},
		{429, "[]", "HTTP 429", "0 subdomain baru"},
	} {
		certificateHTTP = &http.Client{Transport: chaosTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		note := s.enrichScanInventory(ctx, work, state)
		lines := strings.Split(note, "\n")
		if len(lines) != 3 || !strings.HasPrefix(lines[1], "crt.sh:") || !strings.Contains(lines[1], tc.certificateNote) ||
			!strings.HasPrefix(lines[2], "Subfinder:") || !strings.Contains(lines[2], tc.subfinderNote) {
			t.Fatal(note)
		}
	}
	certificateHTTP = &http.Client{Transport: chaosTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"name_value":"leaf.passive-fixture.test"}]`))}, nil
	})}
	t.Setenv("PDCP_API_KEY", "test-token")
	oldChaos := chaosHTTP
	defer func() { chaosHTTP = oldChaos }()
	chaosHTTP = &http.Client{Transport: chaosTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"domain":"passive-fixture.test","subdomains":["leaf"]}`))}, nil
	})}
	otherAsset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": "passive-fixture.test", "environment": "staging"}, 201)["id"].(string)
	otherProject := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Other passive fixture"}, 201)["id"].(string)
	defer s.DB.Exec(ctx, "DELETE FROM projects WHERE id=$1", otherProject)
	otherBase := "/api/projects/" + otherProject
	call(t, r, alice, "POST", otherBase+"/assets", map[string]any{"kind": "domain", "value": "passive-fixture.test", "environment": "staging"}, 201)
	cert := filepath.Join(dir, "fixture.v1.json")
	if err := os.WriteFile(cert, []byte(`{"dns_names":["leaf.passive-fixture.test","*.passive-fixture.test","otherpassive-fixture.test"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	defer s.DB.Exec(ctx, "DELETE FROM certspotter_hosts WHERE hostname=ANY($1::text[])", []string{"leaf.passive-fixture.test", "otherpassive-fixture.test"})
	info, err := os.Stat(cert)
	if err != nil {
		t.Fatal(err)
	}
	wantSources := []any{"Cert Spotter", "Chaos", "Subfinder / fixture", "crt.sh"}
	for round := 0; round < 2; round++ {
		for _, assetID := range []string{asset, otherAsset} {
			for _, source := range []string{"certificates", "chaos", "subfinder"} {
				wantAdded := float64(0)
				if round == 0 && (source == "chaos" || assetID != asset) {
					wantAdded = 1
				}
				row := call(t, r, alice, "POST", base+"/assets/"+assetID+"/"+source, nil, 200)
				if row["added"] != wantAdded || row["total"] != float64(1) {
					t.Fatalf("round %d, asset %s, source %s: want 1 total and %v added, got %v", round+1, assetID, source, wantAdded, row)
				}
			}
		}
		if err := s.importCertificateFile(ctx, cert, info); err != nil {
			t.Fatal(err)
		}
		rows := call(t, r, alice, "GET", base+"/inventory?status=found", nil, 200)["items"].([]any)
		if len(rows) != 2 {
			t.Fatalf("round %d: want one discovered hostname per environment, got %v", round+1, rows)
		}
		for index, environment := range []string{"staging", "test"} {
			row := rows[index].(map[string]any)
			if row["value"] != "leaf.passive-fixture.test" || row["environment"] != environment || row["asset"] != nil {
				t.Fatalf("round %d: unexpected inventory row for %s: %v", round+1, environment, row)
			}
			sources := row["sources"].([]any)
			slices.SortFunc(sources, func(a, b any) int { return strings.Compare(a.(string), b.(string)) })
			if !slices.Equal(sources, wantSources) {
				t.Fatalf("round %d, environment %s: want sources %v, got %v", round+1, environment, wantSources, sources)
			}
		}
	}
	rows := call(t, r, alice, "GET", otherBase+"/inventory?status=found", nil, 200)["items"].([]any)
	if len(rows) != 1 {
		t.Fatalf("other project: want a single Cert Spotter discovery, got %v", rows)
	}
	row := rows[0].(map[string]any)
	if row["value"] != "leaf.passive-fixture.test" || !slices.Equal(row["sources"].([]any), []any{"Cert Spotter"}) {
		t.Fatalf("other project: want only the shared Cert Spotter observation, got %v", row)
	}
}
