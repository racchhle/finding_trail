package workspace

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	input := "GET /?access_token=secret123&ok=yes HTTP/1.1\r\nAuthorization: Bearer abc.def.ghi\r\nCookie: sessionid=cookie123\r\nSet-Cookie: csrf=csrf123; HttpOnly\r\nX-Api-Key: key123\r\n\r\n{\"password\":\"secret456\",\"refresh_token\":\"refresh123\",\"safe\":\"visible\"}"
	result := Redact(input)
	for _, secret := range []string{"secret123", "abc.def.ghi", "cookie123", "csrf123", "key123", "secret456", "refresh123"} {
		if strings.Contains(result, secret) {
			t.Fatalf("secret survived redaction: %q", secret)
		}
	}
	if !strings.Contains(result, "visible") || !strings.Contains(result, "ok=yes") {
		t.Fatal("ordinary evidence was lost")
	}
	if Redact(result) != result {
		t.Fatal("redaction must be idempotent")
	}
}
func TestNormalizeAsset(t *testing.T) {
	for _, tc := range []struct {
		kind, value, want string
		valid             bool
	}{
		{"ip", "192.0.2.10", "192.0.2.10", true},
		{"ip", "2001:db8::1", "2001:db8::1", true},
		{"domain", "EXAMPLE.test", "example.test", true},
		{"subdomain", "api.example.test", "api.example.test", true},
		{"api", "https://api.example.test/v1", "https://api.example.test/v1", true},
		{"ip", "example.test", "", false}, {"domain", "192.0.2.10", "", false},
		{"domain", "bad/path", "", false}, {"api", "file:///etc/passwd", "", false},
		{"api", "https://user:password@example.test", "", false},
		{"api", "https://api.example.test/?token=secret", "", false},
	} {
		t.Run(tc.kind+tc.value, func(t *testing.T) {
			got, err := NormalizeAsset(tc.kind, tc.value)
			if (err == nil) != tc.valid {
				t.Fatalf("unexpected validity: %v", err)
			}
			if tc.valid && got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}
func TestValidatePorts(t *testing.T) {
	for _, value := range []string{"", "443", "80,443,8443"} {
		if !ValidPorts(value) {
			t.Fatalf("rejected %q", value)
		}
	}
	for _, value := range []string{"0", "65536", "abc", "80,,443", "80; DROP TABLE assets"} {
		if ValidPorts(value) {
			t.Fatalf("accepted %q", value)
		}
	}
}

func TestRedactNumericJSONSecrets(t *testing.T) {
	result := Redact(`{"password":123456789,"access_token":987654321,"quantity":42}`)
	if strings.Contains(result, "123456789") || strings.Contains(result, "987654321") {
		t.Fatal("numeric JSON credentials were not redacted")
	}
	if !strings.Contains(result, `"quantity":42`) {
		t.Fatal("ordinary numeric data changed")
	}
}

func TestRedactCredentialAliases(t *testing.T) {
	result := Redact(`{"accessToken":"camelSecret","refresh-token":"hyphenSecret","apiKey":"keySecret","clientSecret":"clientSecretValue"}` + "\nGET /?session_id=querySecret")
	for _, secret := range []string{"camelSecret", "hyphenSecret", "keySecret", "clientSecretValue", "querySecret"} {
		if strings.Contains(result, secret) {
			t.Fatal("credential key alias was not redacted")
		}
	}
}
