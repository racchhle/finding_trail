package workspace

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const scanProfile = "http-baseline-v1"
const safeInjectionScanProfile = "web-safe-injection-v1"
const nucleiSQLiScanProfile = "nuclei-sqli-v1"
const corsMisconfigurationScanProfile = "cors-misconfiguration-v1"

var safeInjectionParameterName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,19}$`)

type ScanTarget struct {
	Asset          ScopeAsset `json:"asset"`
	URL            string     `json:"url"`
	Parameters     []string   `json:"parameters,omitempty"`
	NucleiSQLiMode string     `json:"-"`
	CORSMode       bool       `json:"-"`
}

func safeInjectionParameters(input []string) ([]string, error) {
	blocked := map[string]bool{"auth": true, "callback": true, "cookie": true, "file": true, "host": true, "include": true, "key": true, "next": true, "password": true, "path": true, "redirect": true, "secret": true, "session": true, "target": true, "token": true, "uri": true, "url": true}
	if len(input) < 1 || len(input) > 3 {
		return nil, errors.New("Pilih 1 sampai 3 parameter GET untuk pengujian injeksi aman")
	}
	out := make([]string, len(input))
	seen := map[string]bool{}
	for i, value := range input {
		value = strings.ToLower(strings.TrimSpace(value))
		if !safeInjectionParameterName.MatchString(value) || blocked[value] || seen[value] {
			return nil, errors.New("Parameter injeksi aman tidak valid atau berpotensi sensitif")
		}
		seen[value] = true
		out[i] = value
	}
	return out, nil
}

func scanTargets(assets []ScopeAsset) ([]ScanTarget, error) {
	out := []ScanTarget{}
	seen := map[string]bool{}
	invalid := errors.New("Target scan harus berupa HTTP(S), tanpa credential/query, dan sesuai batas port/path scope")
	for _, a := range assets {
		if !uuid.MatchString(a.ID) || seen[a.ID] {
			return nil, invalid
		}
		seen[a.ID] = true
		var urls []string
		if a.Kind == "api" {
			urls = []string{a.Value}
		} else {
			ports := strings.Split(a.Ports, ",")
			if a.Ports == "" {
				ports = []string{"443"}
			}
			for _, p := range ports {
				p = strings.TrimSpace(p)
				if !validPort(p) {
					return nil, invalid
				}
				scheme := "https"
				if p == "80" {
					scheme = "http"
				}
				urls = append(urls, scheme+"://"+net.JoinHostPort(a.Value, p)+"/")
			}
		}
		for _, v := range urls {
			u, err := url.Parse(v)
			if err != nil || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(v, "\r\n\t\\\x00") || nestedPathEncoding.MatchString(u.Path) || strings.IndexFunc(u.Path, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
				return nil, invalid
			}
			parsed, err := parseNucleiTarget(v, "")
			if err != nil || !parsed.HasPath {
				return nil, invalid
			}
			if a.Path != "" {
				if strings.ContainsAny(a.Path, "?#\\\r\n\x00") || strings.Contains(a.Path, "%") || path.Clean(a.Path) != a.Path {
					return nil, invalid
				}
				if withinPath(a.Path, parsed.Path) {
					parsed.Path = a.Path
				} else if !withinPath(parsed.Path, a.Path) {
					return nil, invalid
				}
			}
			u.Path = parsed.Path
			if strings.HasSuffix(v, "/") && !strings.HasSuffix(u.Path, "/") {
				u.Path += "/"
			}
			u.RawPath = ""
			actual, err := parseNucleiTarget(u.String(), "")
			if err != nil || len(MatchNucleiScope(actual, []ScopeAsset{a})) != 1 {
				return nil, invalid
			}
			out = append(out, ScanTarget{Asset: a, URL: u.String()})
		}
	}
	if len(out) < 1 || len(out) > 10 {
		return nil, errors.New("Pilih 1 sampai 10 target HTTP(S), termasuk port tambahan")
	}
	return out, nil
}

// Metadata and non-unicast addresses remain forbidden even with a private lab allowlist.
func scanIPAllowed(ip netip.Addr, allow []netip.Prefix) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || (!ip.IsGlobalUnicast() && !ip.IsLoopback()) || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip == netip.MustParseAddr("100.100.100.200") || ip == netip.MustParseAddr("fd00:ec2::254") || netip.MustParsePrefix("64:ff9b::/96").Contains(ip) || netip.MustParsePrefix("64:ff9b:1::/48").Contains(ip) || netip.MustParsePrefix("2002::/16").Contains(ip) || netip.MustParsePrefix("2001::/32").Contains(ip) || netip.MustParsePrefix("0.0.0.0/8").Contains(ip) {
		return false
	}
	protected := ip.IsPrivate() || ip.IsLoopback() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) || netip.MustParsePrefix("198.18.0.0/15").Contains(ip) || netip.MustParsePrefix("192.0.0.0/24").Contains(ip)
	if !protected {
		return true
	}
	for _, p := range allow {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
func scanIPListed(ip netip.Addr, allow []netip.Prefix) bool {
	ip = ip.Unmap()
	for _, p := range allow {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
func nextScanTime(now time.Time, frequency, clock string, weekday int) (time.Time, error) {
	invalid := errors.New("Jadwal harus harian/mingguan, jam HH:MM WIB, dan hari 0 sampai 6")
	if len(clock) != 5 || clock[2] != ':' || weekday < 0 || weekday > 6 || (frequency != "daily" && frequency != "weekly") {
		return time.Time{}, invalid
	}
	h, e1 := strconv.Atoi(clock[:2])
	m, e2 := strconv.Atoi(clock[3:])
	if e1 != nil || e2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return time.Time{}, invalid
	}
	zone := time.FixedZone("Asia/Jakarta", 7*3600)
	local := now.In(zone)
	candidate := time.Date(local.Year(), local.Month(), local.Day(), h, m, 0, 0, zone)
	for !candidate.After(now) || (frequency == "weekly" && int(candidate.Weekday()) != weekday) {
		candidate = candidate.AddDate(0, 0, 1)
	}
	return candidate.UTC(), nil
}
