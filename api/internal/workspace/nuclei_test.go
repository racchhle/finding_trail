package workspace

import (
	"strings"
	"testing"
)

func TestParseNucleiJSONL(t *testing.T) {
	line := `{"template-id":"synthetic-check","type":"http","matcher-name":"body","host":"https://SHOP.example.test","matched-at":"https://SHOP.example.test/api/products?token=privateValue","info":{"name":"Synthetic finding","severity":"high","description":"Authorization: Bearer scannerSecret","remediation":"Use safe queries"},"request":"Cookie: rawCookie","response":"private raw response","timestamp":"2026-11-11T00:00:00Z"}`
	rows, err := ParseNuclei([]byte("\xef\xbb\xbf" + line + "\r\n\nnot-json\n" + line + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Line != 1 || rows[1].Line != 3 || rows[2].Line != 4 {
		t.Fatalf("physical lines lost: %+v", rows)
	}
	if rows[0].Error != "" || rows[1].Error == "" || rows[2].DuplicateOf != 1 {
		t.Fatalf("bad row validation: %+v", rows)
	}
	first := rows[0]
	if first.TemplateID != "synthetic-check" || first.SourceSeverity != "high" || first.Severity != "high" {
		t.Fatal("source metadata missing")
	}
	if strings.Contains(first.Endpoint+first.Description, "privateValue") || strings.Contains(first.Description, "scannerSecret") {
		t.Fatal("preview exposed credentials")
	}
	changed := strings.Replace(line, "2026-11-11T00:00:00Z", "2026-11-12T00:00:00Z", 1)
	again, err := ParseNuclei([]byte(changed))
	if err != nil || again[0].Fingerprint != first.Fingerprint {
		t.Fatal("timestamp must not create another logical result")
	}
	changed = strings.Replace(line, "/api/products", "/api/orders", 1)
	different, _ := ParseNuclei([]byte(changed))
	if different[0].Fingerprint == first.Fingerprint {
		t.Fatal("different endpoint was deduplicated")
	}
	unknown, _ := ParseNuclei([]byte(`{"template-id":"context","host":"example.test","type":"dns","info":{"severity":"unknown"}}`))
	if unknown[0].Error != "" || unknown[0].Severity != "" || unknown[0].SourceSeverity != "unknown" {
		t.Fatal("unknown severity must require explicit final rating")
	}
	for _, input := range []string{"", strings.Repeat("x", (2<<20)+1), string([]byte{0xff})} {
		if _, err := ParseNuclei([]byte(input)); err == nil {
			t.Fatal("invalid or oversized file accepted")
		}
	}
}
func TestNucleiScopeMatching(t *testing.T) {
	scopes := []ScopeAsset{
		{ID: "domain", Kind: "domain", Value: "example.test", Environment: "staging", Ports: "443", Path: "/api"},
		{ID: "subdomain", Kind: "subdomain", Value: "api.example.test", Environment: "staging", Ports: "443"},
		{ID: "api", Kind: "api", Value: "https://shop.example.test/api/v1", Environment: "staging"},
		{ID: "ip", Kind: "ip", Value: "192.0.2.10", Environment: "test", Ports: "8080"},
		{ID: "ipv6", Kind: "ip", Value: "2001:db8::1", Environment: "test", Ports: "443"},
	}
	cases := []struct{ target, port, want string }{
		{"https://example.test/api/products", "", "domain"},
		{"https://example.test/api-evil", "", ""},
		{"https://example.test/api/../admin", "", ""},
		{"https://example.test/api/%2e%2e/admin", "", ""},
		{"https://example.test.evil.test/api", "", ""},
		{"http://example.test/api", "", ""},
		{"https://api.example.test/", "", "subdomain"},
		{"https://other.example.test/api", "", ""},
		{"https://shop.example.test/api/v1/products", "", "api"},
		{"https://shop.example.test/api/v10", "", ""},
		{"http://shop.example.test/api/v1", "", ""},
		{"http://192.0.2.10:8080/", "", "ip"},
		{"https://[2001:db8::1]/", "", "ipv6"},
		{"example.test", "", ""},
		{"api.example.test", "443", "subdomain"},
	}
	for _, tc := range cases {
		t.Run(tc.target+tc.port, func(t *testing.T) {
			target, err := parseNucleiTarget(tc.target, tc.port)
			if err != nil {
				t.Fatal(err)
			}
			matches := MatchNucleiScope(target, scopes)
			if tc.want == "" {
				if len(matches) != 0 {
					t.Fatalf("out-of-scope target matched: %+v", matches)
				}
			} else if len(matches) != 1 || matches[0].ID != tc.want {
				t.Fatalf("wrong scope: %+v", matches)
			}
		})
	}
	target, _ := parseNucleiTarget("https://example.test/api", "")
	scopes = append(scopes, ScopeAsset{ID: "production", Kind: "domain", Value: "example.test", Environment: "production", Ports: "443", Path: "/api"})
	if len(MatchNucleiScope(target, scopes)) != 2 {
		t.Fatal("environment ambiguity must remain visible")
	}
	for _, raw := range []string{"file:///etc/passwd", "https://user:pass@example.test/", "https://example.test:0/", "javascript:alert(1)"} {
		if _, err := parseNucleiTarget(raw, ""); err == nil {
			t.Fatalf("invalid target accepted: %s", raw)
		}
	}
}

func TestNucleiLimitsAndFailureRows(t *testing.T) {
	valid := `{"template-id":"synthetic","type":"http","matched-at":"https://example.test/","info":{"name":"Synthetic","severity":"info"}}`
	for _, input := range []string{strings.Repeat(valid+"\n", 1001), `{"large":"` + strings.Repeat("x", 129<<10) + `"}`} {
		if _, err := ParseNuclei([]byte(input)); err == nil {
			t.Fatal("record/line limit not enforced")
		}
	}
	for _, input := range []string{
		strings.TrimSuffix(valid, "}") + `,"matcher-status":false}`,
		strings.TrimSuffix(valid, "}") + `,"error":"privateFailureDetail"}`,
		strings.Replace(valid, "Synthetic", strings.Repeat("x", 190)+"?token=a", 1),
	} {
		rows, err := ParseNuclei([]byte(input))
		if err != nil {
			t.Fatal(err)
		}
		if rows[0].Error == "" {
			t.Fatal("failed or oversized sanitized result accepted")
		}
		if strings.Contains(rows[0].Error, "privateFailureDetail") {
			t.Fatal("raw scanner error exposed")
		}
	}
}
func TestNucleiCanonicalIPv6AndAmbiguityBound(t *testing.T) {
	target, err := parseNucleiTarget("https://[2001:0db8:0:0::1]/", "")
	if err != nil {
		t.Fatal(err)
	}
	if target.Host != "2001:db8::1" {
		t.Fatal("IPv6 target not normalized")
	}
	if _, err = parseNucleiTarget("https://example.test/api/%252e%252e/admin", ""); err == nil {
		t.Fatal("nested path encoding should require manual review")
	}
	assets := make([]ScopeAsset, 1000)
	for i := range assets {
		assets[i] = ScopeAsset{ID: "same-host", Kind: "domain", Value: "example.test", Environment: "different"}
	}
	target, _ = parseNucleiTarget("https://example.test/", "")
	if len(MatchNucleiScope(target, assets)) > 21 {
		t.Fatal("ambiguity response is not bounded")
	}
}
func TestAssetValueBoundForImport(t *testing.T) {
	if _, err := NormalizeAsset("api", "https://example.test/"+strings.Repeat("x", 2001)); err == nil {
		t.Fatal("unbounded API asset accepted")
	}
}
