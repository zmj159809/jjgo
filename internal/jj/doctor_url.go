package jj

import (
	"net/url"
	"strings"
)

// RemoteURLSafeForLog reports whether a remote target may be shown or logged.
// A signed query can carry secrets under arbitrary parameter names, so decline
// every URL query/fragment. SSH usernames and scp-style paths remain supported.
func RemoteURLSafeForLog(raw string) bool {
	s := strings.TrimSpace(raw)
	if strings.ContainsAny(s, "?#\r\n\x00") {
		return false
	}
	if !strings.Contains(s, "://") {
		return !strings.HasPrefix(strings.ToLower(s), "http:") && !strings.HasPrefix(strings.ToLower(s), "https:") && !strings.Contains(s, "::") && !strings.HasPrefix(s, "//")
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" {
		return false
	}
	if u.User == nil {
		return true
	}
	_, password := u.User.Password()
	return strings.EqualFold(u.Scheme, "ssh") && !password
}
