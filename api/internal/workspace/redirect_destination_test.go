package workspace

import (
	"net/http"
	"net/url"
	"testing"
)

func TestRedirectDestination(t *testing.T) {
	base, _ := url.Parse("https://panel.example.test/start/")
	for _, tc := range []struct {
		status int
		location, want string
	}{
		{302, "https://user:pass@example.test:2083/login?token=secret#session", "https://example.test:2083/login"},
		{307, "../login", "https://panel.example.test/login"},
		{200, "/login", ""},
		{301, "", ""},
		{308, "javascript:alert(1)", ""},
	} {
		response := &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {tc.location}}}
		if got := redirectDestination(base, response); got != tc.want {
			t.Errorf("status %d location %q: got %q, want %q", tc.status, tc.location, got, tc.want)
		}
	}
}
