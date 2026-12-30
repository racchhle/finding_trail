//go:build integration

package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"testing"

	"finding_trail/api/internal/auth"
	"github.com/gin-gonic/gin"
)

const alice = "10000000-0000-4000-8000-000000000001"
const bob = "10000000-0000-4000-8000-000000000002"
const outsider = "10000000-0000-4000-8000-000000000003"

func testServer(t *testing.T) (*Server, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	s, err := Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.DB.Close)
	r := gin.New()
	g := r.Group("/api", func(c *gin.Context) {
		c.Set("user", auth.User{Subject: c.GetHeader("X-Test-Subject"), Issuer: "test"})
		c.Next()
	})
	s.Register(g)
	return s, r
}
func call(t *testing.T, r *gin.Engine, who, method, path string, input any, status int) map[string]any {
	t.Helper()
	var body []byte
	var err error
	if input != nil {
		body, err = json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("X-Test-Subject", who)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != status {
		t.Fatalf("%s %s as %s = %d want %d: %s", method, path, who, res.Code, status, res.Body.String())
	}
	result := map[string]any{}
	if err = json.Unmarshal(res.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}
func TestDeleteScopeAsset(t *testing.T) {
	s, r := testServer(t)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Delete scope fixture"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project + "/assets"
	id := call(t, r, alice, "POST", base, map[string]any{"kind": "domain", "value": "remove.example.test", "environment": "test"}, 201)["id"].(string)
	call(t, r, outsider, "DELETE", base+"/"+id, nil, 404)
	call(t, r, alice, "DELETE", base+"/"+id, nil, 200)
	call(t, r, alice, "DELETE", base+"/"+id, nil, 404)
}

func TestProjectIsolation(t *testing.T) {
	s, r := testServer(t)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Isolation test", "description": "synthetic"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p)
	base := "/api/projects/" + p
	call(t, r, outsider, "GET", base, nil, 404)
	call(t, r, outsider, "GET", base+"/assets", nil, 404)
	call(t, r, outsider, "GET", base+"/members", nil, 404)
	own := call(t, r, outsider, "GET", "/api/projects", nil, 200)
	for _, item := range own["items"].([]any) {
		if item.(map[string]any)["id"] == p {
			t.Fatal("project leaked to outsider")
		}
	}
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": bob, "role": "developer"}, 201)
	call(t, r, bob, "GET", base, nil, 200)
	call(t, r, bob, "POST", base+"/members", map[string]any{"subject": outsider, "role": "pentester"}, 403)
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": alice, "role": "developer"}, 409)
	for _, a := range []map[string]any{
		{"kind": "ip", "value": "192.0.2.10", "environment": "test", "ports": "443", "path": ""},
		{"kind": "domain", "value": "example.test", "environment": "test", "ports": "443", "path": "/api"},
	} {
		call(t, r, alice, "POST", base+"/assets", a, 201)
		call(t, r, bob, "POST", base+"/assets", a, 403)
	}
	bad := map[string]any{"kind": "domain", "value": "192.0.2.10", "environment": "test"}
	call(t, r, alice, "POST", base+"/assets", bad, 400)
	assets := call(t, r, alice, "GET", base+"/assets", nil, 200)["items"].([]any)
	if len(assets) != 2 {
		t.Fatalf("IP and domain were not distinct: %d", len(assets))
	}
}

func TestManualFindingEvidenceAndValidation(t *testing.T) {
	s, r := testServer(t)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Finding lifecycle test"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p)
	base := "/api/projects/" + p
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": bob, "role": "developer"}, 201)
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": "https://shop.example.test/api", "environment": "test"}, 201)["id"].(string)
	input := map[string]any{"assetId": asset, "title": "Synthetic SQL injection", "endpoint": "/api/products?token=endpointSecret", "description": "Manual synthetic test", "impact": "Observed synthetic data exposure", "recommendation": "Use parameterized queries", "assignedTo": bob, "catalogId": "", "severity": "high", "ratingReason": "Observed sensitive data exposure in demo"}
	f := call(t, r, alice, "POST", base+"/findings", input, 201)["id"].(string)
	path := base + "/findings/" + f
	call(t, r, bob, "GET", path, nil, 404)
	call(t, r, outsider, "GET", path, nil, 404)
	call(t, r, alice, "POST", path+"/validations", map[string]any{"decision": "confirmed", "note": "Observed impact"}, 400)
	ev := call(t, r, alice, "POST", path+"/evidence", map[string]any{"kind": "request_response", "title": "Synthetic HTTP evidence", "text": "Authorization: Bearer tokenSecret\r\nCookie: session=cookieSecret\r\nGET /?api_key=querySecret\r\n\r\nObserved synthetic data", "reviewed": true}, 201)["id"].(string)
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": outsider, "role": "developer"}, 201)
	call(t, r, outsider, "GET", path, nil, 404)
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	imageInput := append(pngData.Bytes(), []byte("metadataSecret")...)
	screenshot := call(t, r, alice, "POST", path+"/evidence", map[string]any{"kind": "screenshot", "title": "Sanitized screenshot", "image": imageInput, "reviewed": true}, 201)["id"].(string)
	var persistedImage []byte
	if err := s.DB.QueryRow(context.Background(), "SELECT image FROM evidence WHERE id=$1", screenshot).Scan(&persistedImage); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(persistedImage, []byte("metadataSecret")) {
		t.Fatal("original image trailing metadata was persisted")
	}
	if _, err := png.Decode(bytes.NewReader(persistedImage)); err != nil {
		t.Fatal(err)
	}
	var stored, endpoint string
	if err := s.DB.QueryRow(context.Background(), "SELECT text FROM evidence WHERE id=$1", ev).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(context.Background(), "SELECT endpoint FROM findings WHERE id=$1", f).Scan(&endpoint); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"tokenSecret", "cookieSecret", "querySecret", "endpointSecret"} {
		if bytes.Contains([]byte(stored+endpoint), []byte(secret)) {
			t.Fatalf("plaintext secret persisted: %s", secret)
		}
	}
	call(t, r, bob, "GET", path+"/evidence", nil, 404)
	call(t, r, alice, "POST", path+"/evidence", map[string]any{"kind": "note", "title": "Unreviewed", "text": "text", "reviewed": false}, 400)
	call(t, r, alice, "POST", path+"/evidence", map[string]any{"kind": "screenshot", "title": "Invalid file", "image": []byte("<svg>bad</svg>"), "reviewed": true}, 400)
	input["ratingReason"] = ""
	call(t, r, alice, "PUT", path, input, 200)
	call(t, r, alice, "POST", path+"/validations", map[string]any{"decision": "confirmed", "note": "Observed impact"}, 400)
	input["ratingReason"] = "Observed sensitive data exposure in demo"
	call(t, r, alice, "PUT", path, input, 200)
	call(t, r, alice, "POST", path+"/validations", map[string]any{"decision": "confirmed", "note": "Impact confirmed with sanitized evidence"}, 201)
	call(t, r, outsider, "GET", path, nil, 404)
	hidden := call(t, r, outsider, "GET", base+"/findings", nil, 200)["items"].([]any)
	if len(hidden) != 0 {
		t.Fatal("unassigned developer saw another developer's findings")
	}
	call(t, r, outsider, "GET", path+"/evidence/"+screenshot+"/file", nil, 404)
	fileRequest := httptest.NewRequest("GET", path+"/evidence/"+screenshot+"/file", nil)
	fileRequest.Header.Set("X-Test-Subject", bob)
	fileResponse := httptest.NewRecorder()
	r.ServeHTTP(fileResponse, fileRequest)
	if fileResponse.Code != 200 || fileResponse.Header().Get("Content-Type") != "image/png" {
		t.Fatal("assigned developer could not view sanitized screenshot")
	}
	found := call(t, r, bob, "GET", path, nil, 200)
	if found["status"] != "confirmed" || found["sourceSeverity"] != nil {
		t.Fatal("wrong finding status or invented source severity")
	}
	call(t, r, bob, "POST", path+"/validations", map[string]any{"decision": "false_positive", "note": "not allowed"}, 403)
	call(t, r, bob, "GET", path+"/evidence", nil, 200)
	call(t, r, alice, "PUT", path, input, 409)
	call(t, r, alice, "POST", path+"/validations", map[string]any{"decision": "confirmed", "note": "duplicate"}, 409)
	history := call(t, r, bob, "GET", path+"/validations", nil, 200)["items"].([]any)
	if len(history) != 1 {
		t.Fatal("validation history missing or duplicate")
	}
	other := call(t, r, outsider, "POST", "/api/projects", map[string]any{"name": "Other project"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", other)
	call(t, r, outsider, "GET", "/api/projects/"+other+"/findings/"+f+"/evidence/"+ev+"/file", nil, 404)
	f2 := call(t, r, alice, "POST", base+"/findings", input, 201)["id"].(string)
	call(t, r, alice, "POST", base+"/findings/"+f2+"/validations", map[string]any{"decision": "false_positive", "note": ""}, 400)
	call(t, r, alice, "POST", base+"/findings/"+f2+"/validations", map[string]any{"decision": "false_positive", "note": "Synthetic input was not reproducible"}, 201)
	call(t, r, bob, "GET", base+"/findings/"+f2, nil, 200)
	catalog := call(t, r, alice, "GET", "/api/catalog", nil, 200)
	if len(catalog["items"].([]any)) == 0 {
		t.Fatal("VRT catalogue missing")
	}
}

func TestCatalogDeviationRequiresReason(t *testing.T) {
	s, r := testServer(t)
	p := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "Catalogue rule test"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", p)
	base := "/api/projects/" + p
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": bob, "role": "developer"}, 201)
	asset := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": "example.test", "environment": "test"}, 201)["id"].(string)
	var category CatalogEntry
	for _, entry := range catalogEntries {
		if entry.Severity == "low" {
			category = entry
			break
		}
	}
	input := map[string]any{"assetId": asset, "title": "Synthetic deviation", "description": "Observed condition", "impact": "Observed impact", "recommendation": "Fix", "assignedTo": bob, "severity": "medium", "catalogId": category.ID}
	id := call(t, r, alice, "POST", base+"/findings", input, 201)["id"].(string)
	path := base + "/findings/" + id
	call(t, r, alice, "POST", path+"/validations", map[string]any{"decision": "confirmed", "note": "Observed"}, 400)
	input["ratingReason"] = "Higher observed impact than catalogue baseline"
	call(t, r, alice, "PUT", path, input, 200)
	call(t, r, alice, "POST", path+"/validations", map[string]any{"decision": "confirmed", "note": "Observed with context"}, 201)
	f := call(t, r, alice, "GET", path, nil, 200)
	if f["catalogSeverity"] != "low" || f["severity"] != "medium" || f["catalogVersion"] != catalogVersion {
		t.Fatal("catalogue baseline and final rating were conflated")
	}
}
