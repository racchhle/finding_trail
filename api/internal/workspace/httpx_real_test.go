//go:build httpxreal

package workspace

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

func TestInspectHTTPXLocalService(t *testing.T) {
	var requests atomic.Int32
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/portal/" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html><title>Fixture Portal</title></html>"))
	}))
	defer fixture.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	target := ScanTarget{Asset: ScopeAsset{ID: "local"}, URL: fixture.URL + "/portal/"}
	service, meta, _, err := inspectService(ctx, target, ScanConfig{Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}})
	if err != nil || meta.Status != 200 || meta.Title != "Fixture Portal" || service.IP != "127.0.0.1" || requests.Load() != 1 {
		t.Fatalf("unexpected inspection %+v, requests %d, error %v", meta, requests.Load(), err)
	}
}
