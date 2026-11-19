package workspace

import "testing"

func TestUniqueResultSubdomains(t *testing.T) {
	endpoints := []string{
		"https://API.example.co.id./login", "http://api.example.co.id:8080/health",
		"https://dev.api.example.co.id/", "https://example.co.id/", "https://co.id/",
		"http://192.0.2.10/", "https://[2001:db8::1]/", "http://localhost/", "",
	}
	if got := uniqueResultSubdomains(endpoints); got != 2 {
		t.Fatalf("got %d unique result subdomains, want 2", got)
	}
	if got := uniqueResultSubdomains(nil); got != 0 {
		t.Fatalf("empty results yielded %d subdomains", got)
	}
}
