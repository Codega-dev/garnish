package ticketchat

import (
	"net"
	"strings"
)

// NormalizeEndpoint coerces a hand-typed server address into the GraphQL
// HTTP endpoint the sources need: surrounding whitespace is trimmed, a
// missing scheme defaults to http, and a missing path defaults to /query
// (the codegen server's query route — and the only path wsEndpoint rewrites
// to /subscriptions, so a bare host would otherwise subscribe nowhere).
// "" stays "" — the caller falls back to app settings first and only
// normalizes a value the user actually typed.
func NormalizeEndpoint(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	// Look for the path past the scheme's own "://" slashes.
	rest := s
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
	}
	if i := strings.IndexByte(rest, '/'); i < 0 {
		return s + "/query"
	} else if i == len(rest)-1 {
		return s + "query"
	}
	return s
}

// IsLoopback reports whether endpoint addresses this machine — the case
// where omni and its plugins need no token (an empty bearer is simply
// omitted, and loopback accepts it). Anything else should prompt for one.
func IsLoopback(endpoint string) bool {
	s := strings.TrimSpace(endpoint)
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	host, _, err := net.SplitHostPort(s)
	if err != nil {
		host = s // no port — the whole remainder is the hostname
	}
	host = strings.Trim(strings.ToLower(host), "[]")
	switch host {
	case "localhost", "loopback":
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}
