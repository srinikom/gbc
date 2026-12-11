// Adapted from Go's net/http (Copyright 2009 The Go Authors; BSD
// license): the server's string helpers.

package http

import (
	"path"
	"sort"
	"strconv"
	"strings"
)

// statusTextOr is StatusText, or "status code N" for an unknown code
// (Go's status line for one).
func statusTextOr(code int) string {
	if t := StatusText(code); t != "" {
		return t
	}
	return "status code " + strconv.Itoa(code)
}

// bodyAllowedForStatus reports whether a given response status code
// permits a body (RFC 7230, section 3.3).
func bodyAllowedForStatus(status int) bool {
	switch {
	case status >= 100 && status <= 199:
		return false
	case status == 204:
		return false
	case status == 304:
		return false
	}
	return true
}

// redirectTarget makes a relative redirect target absolute against
// the request's escaped path, cleaning it but keeping a trailing slash
// (Go's Redirect).
func redirectTarget(oldpath string, u string) string {
	scheme, host := urlSchemeHost(u)
	if scheme != "" || host != "" {
		return u
	}
	if oldpath == "" {
		oldpath = "/"
	}
	if u == "" || u[0] != '/' {
		olddir, _ := path.Split(oldpath)
		u = olddir + u
	}
	query := ""
	if i := strings.Index(u, "?"); i != -1 {
		query = u[i:]
		u = u[:i]
	}
	trailing := strings.HasSuffix(u, "/")
	u = path.Clean(u)
	if trailing && !strings.HasSuffix(u, "/") {
		u += "/"
	}
	return u + query
}

// urlSchemeHost returns the scheme and host of a URL reference, as
// url.Parse would find them, for redirectTarget.
func urlSchemeHost(u string) (string, string) {
	for i := 0; i < len(u); i++ {
		c := u[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' {
			continue
		}
		if i > 0 && ('0' <= c && c <= '9' || c == '+' || c == '-' || c == '.') {
			continue
		}
		if c == ':' && i > 0 {
			return u[:i], ""
		}
		break
	}
	if strings.HasPrefix(u, "//") {
		rest := u[2:]
		if i := strings.IndexAny(rest, "/?#"); i >= 0 {
			rest = rest[:i]
		}
		return "", rest
	}
	return "", ""
}

// hexEscapeNonASCII percent-encodes the bytes of s outside ASCII.
func hexEscapeNonASCII(s string) string {
	newLen := 0
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			newLen += 3
		} else {
			newLen++
		}
	}
	if newLen == len(s) {
		return s
	}
	b := make([]byte, 0, newLen)
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			b = append(b, '%')
			b = append(b, "0123456789ABCDEF"[s[i]>>4])
			b = append(b, "0123456789ABCDEF"[s[i]&15])
		} else {
			b = append(b, s[i])
		}
	}
	return string(b)
}

// htmlEscape escapes &, <, >, " and ' as Go's htmlReplacer does.
func htmlEscape(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b = append(b, "&amp;"...)
		case '<':
			b = append(b, "&lt;"...)
		case '>':
			b = append(b, "&gt;"...)
		case '"':
			b = append(b, "&#34;"...)
		case '\'':
			b = append(b, "&#39;"...)
		default:
			b = append(b, s[i])
		}
	}
	return string(b)
}

func sortStrings(s []string) { sort.Strings(s) }

// hasToken reports whether token is one of the comma-separated values
// of v, ignoring case.
func hasToken(v, token string) bool {
	for _, t := range strings.Split(v, ",") {
		if strings.EqualFold(strings.TrimSpace(t), token) {
			return true
		}
	}
	return false
}
