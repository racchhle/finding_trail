//go:build integration

package workspace

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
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
	for _, status := range []int{200, 429} {
		certificateHTTP = &http.Client{Transport: chaosTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("[]"))}, nil
		})}
		note := s.enrichScanInventory(ctx, work, state)
		if strings.Contains(note, "Subfinder") != (status == 429) || (status == 429 && !strings.Contains(note, "1 subdomain baru")) {
			t.Fatal(note)
		}
	}
	for _, added := range []float64{0, 0} {
		row := call(t, r, alice, "POST", path, nil, 200)
		if row["added"] != added || row["total"] != float64(1) {
			t.Fatal(row)
		}
	}
	cert := filepath.Join(dir, "fixture.v1.json")
	if err := os.WriteFile(cert, []byte(`{"dns_names":["leaf.passive-fixture.test","*.passive-fixture.test","otherpassive-fixture.test"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	defer s.DB.Exec(ctx, "DELETE FROM certspotter_hosts WHERE hostname=ANY($1::text[])", []string{"leaf.passive-fixture.test", "otherpassive-fixture.test"})
	info, err := os.Stat(cert)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.importCertificateFile(ctx, cert, info); err != nil {
			t.Fatal(err)
		}
	}
	rows := call(t, r, alice, "GET", base+"/inventory?status=found", nil, 200)["items"].([]any)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	result := rows[0].(map[string]any)
	sources := result["sources"].([]any)
	if result["value"] != "leaf.passive-fixture.test" || len(sources) != 2 || sources[0] != "Cert Spotter" || sources[1] != "Subfinder / fixture" {
		t.Fatal(result)
	}
}
