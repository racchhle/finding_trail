package workspace

import (
	"errors"
	"net"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

type ScopeAsset struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Value       string `json:"value"`
	Environment string `json:"environment"`
	Ports       string `json:"ports"`
	Path        string `json:"path"`
	parsed      *nucleiTarget
}

var nestedPathEncoding = regexp.MustCompile(`(?i)%(?:2e|2f|5c)`)

type nucleiTarget struct {
	Endpoint, Host, Port, Scheme, Path string
	HasPath                            bool
}

func validPort(value string) bool {
	n, err := strconv.Atoi(value)
	return err == nil && n > 0 && n <= 65535
}
func parseNucleiTarget(value, reportedPort string) (nucleiTarget, error) {
	var target nucleiTarget
	invalid := errors.New("Target hasil bukan hostname/IP atau URL HTTP(S) yang valid")
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, "\r\n\t\\\x00") {
		return target, invalid
	}
	if reportedPort != "" && !validPort(reportedPort) {
		return target, errors.New("Port hasil tidak valid")
	}
	if strings.Contains(value, "://") {
		u, err := url.Parse(value)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
			return target, invalid
		}
		target.Host = strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		target.Scheme = u.Scheme
		if ip := net.ParseIP(target.Host); ip != nil {
			target.Host = ip.String()
		} else if !domain.MatchString(target.Host) && target.Host != "localhost" {
			return target, invalid
		}
		target.Port = u.Port()
		if target.Port == "" {
			if u.Scheme == "https" {
				target.Port = "443"
			} else {
				target.Port = "80"
			}
		}
		if !validPort(target.Port) {
			return target, errors.New("Port hasil tidak valid")
		}
		if reportedPort != "" && reportedPort != target.Port {
			return target, errors.New("Port laporan tidak sesuai dengan URL target")
		}
		if nestedPathEncoding.MatchString(u.Path) {
			return target, errors.New("Path memakai encoding bertingkat; perlu peninjauan manual")
		}
		if strings.Contains(u.Path, "\\") {
			return target, invalid
		}
		target.Path = path.Clean("/" + strings.TrimPrefix(u.Path, "/"))
		target.HasPath = true
		// Keep the reported path/query in provenance; only scope comparison cleans traversal segments.
		hostname := target.Host
		if strings.Contains(hostname, ":") {
			hostname = "[" + hostname + "]"
		}
		if u.Port() != "" {
			hostname = net.JoinHostPort(target.Host, u.Port())
		}
		u.Host = hostname
		target.Endpoint = u.String()
	} else {
		host := value
		port := ""
		if ip := net.ParseIP(strings.Trim(value, "[]")); ip != nil {
			host = ip.String()
		} else if strings.Contains(value, ":") {
			var err error
			host, port, err = net.SplitHostPort(value)
			if err != nil {
				return target, invalid
			}
		}
		host = strings.ToLower(strings.TrimSuffix(host, "."))
		if ip := net.ParseIP(host); ip != nil {
			host = ip.String()
		} else if !domain.MatchString(host) && host != "localhost" {
			return target, invalid
		}
		if port != "" && !validPort(port) {
			return target, errors.New("Port hasil tidak valid")
		}
		if port != "" && reportedPort != "" && port != reportedPort {
			return target, errors.New("Port laporan tidak sesuai dengan target")
		}
		if port == "" {
			port = reportedPort
		}
		target.Host = host
		target.Port = port
		target.Endpoint = host
		if port != "" {
			target.Endpoint = net.JoinHostPort(host, port)
		}
	}
	return target, nil
}
func withinPath(target, prefix string) bool {
	prefix = path.Clean("/" + strings.TrimPrefix(prefix, "/"))
	return prefix == "/" || target == prefix || strings.HasPrefix(target, prefix+"/")
}
func MatchNucleiScope(target nucleiTarget, assets []ScopeAsset) []ScopeAsset {
	result := []ScopeAsset{}
	for i := range assets {
		a := &assets[i]
		if a.Kind == "api" {
			if a.parsed == nil {
				parsed, err := parseNucleiTarget(a.Value, "")
				if err != nil {
					continue
				}
				a.parsed = &parsed
			}
			base := a.parsed
			if !target.HasPath || target.Scheme != base.Scheme || target.Host != base.Host || target.Port != base.Port || !withinPath(target.Path, base.Path) {
				continue
			}
		} else {
			if target.Host != a.Value {
				continue
			}
		}
		if a.Ports != "" {
			allowed := false
			for _, p := range strings.Split(a.Ports, ",") {
				if target.Port != "" && target.Port == strings.TrimSpace(p) {
					allowed = true
					break
				}
			}
			if !allowed {
				continue
			}
		}
		if a.Path != "" && a.Path != "/" {
			if !target.HasPath || !withinPath(target.Path, a.Path) {
				continue
			}
		}
		result = append(result, *a)
		if len(result) > 20 {
			break
		}
	}
	return result
}
