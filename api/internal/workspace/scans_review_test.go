package workspace

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

func TestScanMetadataNeverAllowed(t *testing.T) {
	allow := []netip.Prefix{netip.MustParsePrefix("fd00::/8"), netip.MustParsePrefix("0.0.0.0/0")}
	for _, value := range []string{"fd00:ec2::254", "169.254.169.254", "100.100.100.200", "64:ff9b::a9fe:a9fe", "2002:7f00:1::"} {
		if scanIPAllowed(netip.MustParseAddr(value), allow) {
			t.Errorf("metadata/tunnel allowed %s", value)
		}
	}
}
func TestScanTrailingSlash(t *testing.T) {
	targets, err := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: "https://shop.example.test/docs/"}})
	if err != nil || targets[0].URL != "https://shop.example.test/docs/" {
		t.Fatal("changed trailing slash semantics", targets, err)
	}
}
func TestScanGatewayClientCancellationAndFence(t *testing.T) {
	cancelled := make(chan struct{}, 1)
	started := make(chan struct{}, 1)
	var hits atomic.Int64
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		select {
		case started <- struct{}{}:
		default:
		}
		<-r.Context().Done()
		select {
		case cancelled <- struct{}{}:
		default:
		}
	}))
	defer fixture.Close()
	targets, _ := scanTargets([]ScopeAsset{{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: fixture.URL}})
	var permit atomic.Bool
	permit.Store(true)
	state := &scanRunState{authorize: func(context.Context) error {
		if !permit.Load() {
			return context.Canceled
		}
		return nil
	}}
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	gateway, err := newScanGateway(context.Background(), targets[0], []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, nil, ticker, state)
	if err != nil {
		t.Fatal(err)
	}
	defer gateway.Close()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", gateway.URL+"/", nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		res, e := http.DefaultClient.Do(req)
		if e == nil {
			io.Copy(io.Discard, res.Body)
			res.Body.Close()
		}
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("target not reached")
	}
	cancel()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("outbound request outlived caller")
	}
	<-done
	permit.Store(false)
	res, err := http.Get(gateway.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if hits.Load() != 1 || res.StatusCode != 403 {
		t.Fatal("revoked job emitted another outbound request")
	}
}
