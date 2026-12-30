//go:build integration

package workspace

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestInventoryURLWorkflow(t *testing.T) {
	s, r := testServer(t)
	project := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "URL fixture"}, 201)["id"].(string)
	defer s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", project)
	base := "/api/projects/" + project + "/assets"
	makeAsset := func(env string) string {
		return call(t, r, alice, "POST", base, map[string]any{"kind": "api", "value": "https://url.example.test/app", "environment": env}, 201)["id"].(string)
	}
	path := base + "/" + makeAsset("staging") + "/urls"
	other := base + "/" + makeAsset("production") + "/urls"
	in := map[string]any{"source": "Sitemap", "reviewed": true, "pages": []map[string]any{{"url": "https://url.example.test/app/account?token=sensitive#private"}, {"url": "https://url.example.test/outside"}, {"url": "https://different.example.test/app"}}}
	result := call(t, r, alice, "POST", path, in, 200)
	if result["saved"] != float64(1) || result["skipped"] != float64(2) {
		t.Fatal(result)
	}
	in["source"] = "Crawler"
	in["pages"] = []map[string]any{{"url": "https://url.example.test:443/app/account", "status": 200, "title": "Account"}}
	call(t, r, alice, "POST", path, in, 200)
	list := call(t, r, alice, "GET", path, nil, 200)["items"].([]any)
	if len(list) != 1 {
		t.Fatal(list)
	}
	page := list[0].(map[string]any)
	if page["url"] != "https://url.example.test/app/account" || page["status"] != float64(200) || len(page["sources"].([]any)) != 2 {
		t.Fatal(page)
	}
	if len(call(t, r, alice, "GET", other, nil, 200)["items"].([]any)) != 0 {
		t.Fatal("environment leak")
	}
	endpoint := path + "/" + page["id"].(string) + "/evidence"
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	evidence := map[string]any{"note": "Cookie: secret-session", "image": base64.StdEncoding.EncodeToString(img.Bytes())}
	call(t, r, alice, "POST", endpoint, evidence, 400)
	evidence["reviewed"] = true
	call(t, r, alice, "POST", endpoint, evidence, 201)
	entry := call(t, r, alice, "GET", endpoint, nil, 200)["items"].([]any)[0].(map[string]any)
	if strings.Contains(entry["note"].(string), "secret-session") || entry["hasImage"] != true {
		t.Fatal(entry)
	}
	call(t, r, outsider, "GET", endpoint, nil, 404)
	call(t, r, alice, "GET", other+"/"+page["id"].(string)+"/evidence", nil, 404)
}
