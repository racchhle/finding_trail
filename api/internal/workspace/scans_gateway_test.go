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

func TestScanGatewayNucleiSQLiModes(t *testing.T) {
	var hits atomic.Int64
	var method, rawQuery, body, contentType, credentials string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		method, rawQuery = r.Method, r.URL.RawQuery
		data, _ := io.ReadAll(r.Body)
		body = string(data)
		contentType = r.Header.Get("Content-Type")
		credentials = r.Header.Get("Authorization") + r.Header.Get("Cookie")
		io.WriteString(w, "fixture")
	}))
	defer upstream.Close()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	allow := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}

	t.Run("tags forwards template queries and bounded bodies", func(t *testing.T) {
		targets, _ := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: upstream.URL + "/api"}})
		targets[0].NucleiSQLiMode = "tags"
		messages := []string{}
		state := &scanRunState{progress: func(message string) { messages = append(messages, message) }}
		gateway, err := newScanGateway(context.Background(), targets[0], allow, nil, ticker, state)
		if err != nil {
			t.Fatal(err)
		}
		defer gateway.Close()
		req, _ := http.NewRequest(http.MethodPost, gateway.URL+"/api/item?other=1&name=abc", strings.NewReader("a='"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Bearer synthetic")
		req.Header.Set("Cookie", "synthetic")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 || method != http.MethodPost || rawQuery != "other=1&name=abc" || body != "a='" || contentType != "application/x-www-form-urlencoded" || credentials != "" {
			t.Fatalf("tags request not forwarded safely: %d %s %s %q %q %q", res.StatusCode, method, rawQuery, body, contentType, credentials)
		}
		progress := strings.Join(messages, "\n")
		for _, detail := range []string{"Nuclei SQLi tags", "POST", "other=1", "body 3 byte", "respons HTTP 200"} {
			if !strings.Contains(progress, detail) {
				t.Errorf("request detail %q not reported: %s", detail, progress)
			}
		}
		oversized, _ := http.NewRequest(http.MethodPost, gateway.URL+"/api/item", strings.NewReader(strings.Repeat("x", (64<<10)+1)))
		res, err = http.DefaultClient.Do(oversized)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 403 || hits.Load() != 1 {
			t.Fatalf("oversized body forwarded: %d hits=%d", res.StatusCode, hits.Load())
		}
	})

	t.Run("DAST allows only selected parameters with a larger payload bound", func(t *testing.T) {
		targets, _ := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: upstream.URL + "/api"}})
		targets[0].Parameters = []string{"id", "q"}
		targets[0].NucleiSQLiMode = "dast"
		state := &scanRunState{}
		gateway, err := newScanGateway(context.Background(), targets[0], allow, nil, ticker, state)
		if err != nil {
			t.Fatal(err)
		}
		defer gateway.Close()
		res, err := http.Get(gateway.URL + "/api/item?id=1&q=" + strings.Repeat("x", 201))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(rawQuery, "id=1") || !strings.Contains(rawQuery, strings.Repeat("x", 201)) {
			t.Fatalf("DAST parameters rejected: %d %s", res.StatusCode, rawQuery)
		}
		for _, query := range []string{"?id=1&other=x", "?id=1&q=ok;other=bad", "?id=1&q=" + strings.Repeat("x", 4097)} {
			res, err = http.Get(gateway.URL + "/api/item" + query)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != 403 {
				t.Errorf("unsafe DAST query accepted %q: %d", query, res.StatusCode)
			}
		}
	})
}

func TestScanGatewaySafeInjectionQuery(t *testing.T) {
	var received string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r.URL.RawQuery
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "fixture")
	}))
	defer upstream.Close()
	targets, _ := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: upstream.URL}})
	targets[0].Parameters = []string{"q"}
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	gateway, err := newScanGateway(context.Background(), targets[0], []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, nil, ticker, &scanRunState{})
	if err != nil {
		t.Fatal(err)
	}
	defer gateway.Close()
	res, err := http.Get(gateway.URL + "/?q=1%20AND%201%3D1")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || received != "q=1%20AND%201%3D1" {
		t.Fatalf("safe query not forwarded: %d %q", res.StatusCode, received)
	}
	for _, query := range []string{"?token=x", "?q=x&q=y", "?q=x&safe=y", "?q=" + strings.Repeat("x", 201)} {
		res, err := http.Get(gateway.URL + "/" + query)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Errorf("unsafe query accepted %q: %d", query, res.StatusCode)
		}
	}
}

func TestSQLiGatewayRequestBudget(t *testing.T) {
	var hits atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	stopped, stop := context.WithCancel(context.Background())
	defer stop()
	state := &scanRunState{stopAtLimit: stop}
	ticker := time.NewTicker(time.Microsecond)
	defer ticker.Stop()
	gateway, err := newScanGateway(context.Background(), ScanTarget{URL: upstream.URL, NucleiSQLiMode: "tags"}, []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, nil, ticker, state)
	if err != nil {
		t.Fatal(err)
	}
	defer gateway.Close()
	for i := 0; i <= scanRequestLimit; i++ {
		req, err := http.NewRequest(http.MethodPost, gateway.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			req.Body = io.NopCloser(strings.NewReader(strings.Repeat("a", (64<<10)+1)))
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if i < scanRequestLimit-1 && stopped.Err() != nil {
			t.Fatal("stopped before reaching the budget")
		}
		if i == scanRequestLimit && res.StatusCode != http.StatusTooManyRequests {
			t.Fatal("request after budget was not rejected")
		}
	}
	if stopped.Err() == nil || hits.Load() != scanRequestLimit-1 || state.requests.Load() != hits.Load() {
		t.Fatalf("stopped=%v received=%d reported=%d", stopped.Err(), hits.Load(), state.requests.Load())
	}
}