package workspace

import (
	"net/netip"
	"testing"
	"time"
)

func TestScanTargetPolicy(t *testing.T) {
	good := ScopeAsset{ID: "10000000-0000-4000-8000-000000000001", Kind: "api", Value: "https://shop.example.test/api", Path: "/api/v1", Ports: "443", Environment: "test"}
	targets, err := scanTargets([]ScopeAsset{good})
	if err != nil || len(targets) != 1 || targets[0].URL != "https://shop.example.test/api/v1" {
		t.Fatalf("target: %v %v", targets, err)
	}
	for _, value := range []string{"https://shop.example.test/api?token=secret", "https://shop.example.test/ok%0A0.0.0.0/0", "https://shop.example.test/ok%0Dtest", "https://shop.example.test/ok%00test", "https://user:pass@shop.example.test/api", "https://shop.example.test/%252e%252e/admin"} {
		a := good
		a.Value = value
		if _, err := scanTargets([]ScopeAsset{a}); err == nil {
			t.Errorf("accepted unsafe target %s", value)
		}
	}
	good.Path = "/outside"
	if _, err := scanTargets([]ScopeAsset{good}); err == nil {
		t.Fatal("accepted incompatible path")
	}
	for _, ip := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "::1", "::ffff:127.0.0.1", "100.100.100.200", "224.0.0.1", "0.0.0.0"} {
		if scanIPAllowed(netip.MustParseAddr(ip), nil) {
			t.Errorf("accepted protected IP %s", ip)
		}
	}
	if !scanIPAllowed(netip.MustParseAddr("93.184.216.34"), nil) {
		t.Fatal("public address rejected")
	}
	allow := []netip.Prefix{netip.MustParsePrefix("10.44.0.0/24")}
	if !scanIPAllowed(netip.MustParseAddr("10.44.0.8"), allow) || scanIPAllowed(netip.MustParseAddr("10.45.0.8"), allow) || scanIPAllowed(netip.MustParseAddr("169.254.169.254"), allow) {
		t.Fatal("private allowlist policy")
	}
}
func TestScanScheduleJakarta(t *testing.T) {
	now := time.Date(2026, 11, 12, 2, 0, 0, 0, time.UTC) // Thursday 09:00 WIB
	next, err := nextScanTime(now, "daily", "09:00", 0)
	if err != nil || !next.Equal(time.Date(2026, 11, 13, 2, 0, 0, 0, time.UTC)) {
		t.Fatalf("daily %v %v", next, err)
	}
	next, err = nextScanTime(now, "weekly", "08:00", 4)
	if err != nil || !next.Equal(time.Date(2026, 11, 19, 1, 0, 0, 0, time.UTC)) {
		t.Fatalf("weekly %v %v", next, err)
	}
	for _, clock := range []string{"24:00", "9:00", "12:60", ""} {
		if _, err := nextScanTime(now, "daily", clock, 0); err == nil {
			t.Errorf("invalid time %s", clock)
		}
	}
	if _, err := nextScanTime(now, "hourly", "09:00", 0); err == nil {
		t.Fatal("invalid frequency")
	}
}
