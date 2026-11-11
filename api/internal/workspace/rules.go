package workspace

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var headers = regexp.MustCompile(`(?im)^([ \t]*(?:authorization|proxy-authorization|cookie|set-cookie|x-api-key|x-auth-token)[ \t]*:[ \t]*)[^\r\n]*`)
var jsonSecrets = regexp.MustCompile(`(?i)("(?:authorization|cookie|set-cookie|x-api-key|token|access[_-]?token|refresh[_-]?token|id[_-]?token|password|passwd|secret|client[_-]?secret|api[_-]?key|session|session[_-]?id)"\s*:\s*)"(?:\\.|[^"\\])*"`)
var numericSecrets = regexp.MustCompile(`(?i)("(?:token|access[_-]?token|refresh[_-]?token|id[_-]?token|password|passwd|secret|client[_-]?secret|api[_-]?key|session|session[_-]?id)"\s*:\s*)(?:-?[0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?|true|false|null)`)
var parameters = regexp.MustCompile(`(?i)(\b(?:token|access[_-]?token|refresh[_-]?token|id[_-]?token|password|passwd|secret|client[_-]?secret|api[_-]?key|session|session[_-]?id)=)[^&\s;]*`)
var bearer = regexp.MustCompile(`(?i)\bBearer[ \t]+[A-Za-z0-9._~+/-]+=*`)
var domain = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)
var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func Redact(value string) string {
	value = headers.ReplaceAllString(value, "${1}[REDACTED]")
	value = jsonSecrets.ReplaceAllString(value, `${1}"[REDACTED]"`)
	value = numericSecrets.ReplaceAllString(value, `${1}"[REDACTED]"`)
	value = parameters.ReplaceAllString(value, "${1}[REDACTED]")
	return bearer.ReplaceAllString(value, "Bearer [REDACTED]")
}
func NormalizeAsset(kind, value string) (string, error) {
	value = strings.TrimSpace(value)
	invalid := errors.New("Aset tidak valid untuk jenis yang dipilih")
	if len(value) > 2000 {
		return "", invalid
	}
	switch kind {
	case "ip":
		ip := net.ParseIP(value)
		if ip == nil {
			return "", invalid
		}
		return ip.String(), nil
	case "domain", "subdomain":
		value = strings.ToLower(strings.TrimSuffix(value, "."))
		if len(value) > 253 || !domain.MatchString(value) || net.ParseIP(value) != nil {
			return "", invalid
		}
		return value, nil
	case "api":
		u, err := url.Parse(value)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return "", invalid
		}
		if net.ParseIP(u.Hostname()) == nil && !domain.MatchString(strings.ToLower(u.Hostname())) && u.Hostname() != "localhost" {
			return "", invalid
		}
		if u.Port() != "" && !ValidPorts(u.Port()) {
			return "", invalid
		}
		u.Host = strings.ToLower(u.Host)
		return u.String(), nil
	}
	return "", invalid
}
func ValidPorts(value string) bool {
	if value == "" {
		return true
	}
	for _, part := range strings.Split(value, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	return true
}
func severity(value string) bool {
	return value == "critical" || value == "high" || value == "medium" || value == "low" || value == "info"
}
