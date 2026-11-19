package workspace

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestScanGatewayScopeAndPrivateNetwork(t *testing.T) {
	var hits atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("credential forwarded")
		}
		if r.URL.Path == "/api/redirect" {
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", 302)
			return
		}
		io.WriteString(w, "fixture")
	}))
	defer upstream.Close()
	a := ScopeAsset{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: upstream.URL + "/api"}
	targets, err := scanTargets([]ScopeAsset{a})
	if err != nil {
		t.Fatal(err)
	}
	for _, allow := range [][]netip.Prefix{nil, {netip.MustParsePrefix("127.0.0.1/32")}} {
		state := &scanRunState{}
		gateway, err := newScanGateway(context.Background(), targets[0], allow, nil, time.NewTicker(time.Millisecond), state)
		if err != nil {
			t.Fatal(err)
		}
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, _ := http.NewRequest("GET", gateway.URL+"/api/item", nil)
		req.Header.Set("Authorization", "Bearer synthetic")
		req.Header.Set("Cookie", "synthetic")
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if allow == nil && response.StatusCode != 502 {
			t.Fatal("private target accepted by default")
		}
		if allow != nil {
			if response.StatusCode != 200 {
				t.Fatalf("lab target rejected %d", response.StatusCode)
			}
			for _, p := range []string{"/outside", "/api/../secret", "/api/%252e%252e/secret", "/api/item?token=x"} {
				res, e := client.Get(gateway.URL + p)
				if e != nil {
					t.Fatal(e)
				}
				res.Body.Close()
				if res.StatusCode != 403 {
					t.Errorf("out of scope accepted: %s %d", p, res.StatusCode)
				}
			}
			res, _ := client.Get(gateway.URL + "/api/redirect")
			res.Body.Close()
			if res.StatusCode != 302 {
				t.Fatal("redirect followed")
			}
		}
		gateway.Close()
	}
	if hits.Load() != 2 {
		t.Fatalf("unexpected outbound requests %d", hits.Load())
	}
}
func TestScanGatewayResponseLimit(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, strings.Repeat("x", (1<<20)+1)) }))
	defer upstream.Close()
	state := &scanRunState{}
	targets, _ := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: upstream.URL}})
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	gateway, err := newScanGateway(context.Background(), targets[0], []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, nil, ticker, state)
	if err != nil {
		t.Fatal(err)
	}
	defer gateway.Close()
	res, err := http.Get(gateway.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 502 || !state.limited.Load() {
		t.Fatal("oversized response accepted")
	}
}
