// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package url parses URLs and implements query escaping: GBC standard
// library (docs/design/0050-networking.md), adapted from Go's net/url
// (RFC 3986). Not provided: JoinPath, the binary
// marshaling methods, and Go's GODEBUG settings (colons in http hosts
// are strict, query parameters are limited to 10000).
//
// Written in Go and lowered by go run ./stdlib/lower.
package url

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Error reports an error and the operation and URL that caused it.
type Error struct {
	Op  string
	URL string
	Err error
}

func (e *Error) Unwrap() error { return e.Err }

func (e *Error) Error() string { return e.Op + " " + strconv.Quote(e.URL) + ": " + e.Err.Error() }

// Timeout reports whether the wrapped error is a timeout (never in GBC:
// there are no deadlines).
func (e *Error) Timeout() bool { return false }

// Temporary reports whether the wrapped error is temporary (never).
func (e *Error) Temporary() bool { return false }

type encoding int

const (
	encodePath encoding = 1 + iota
	encodePathSegment
	encodeHost
	encodeZone
	encodeUserPassword
	encodeQueryComponent
	encodeFragment
)

const upperhex = "0123456789ABCDEF"

func ishex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case '0' <= c && c <= '9':
		return c - '0'
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10
	}
	return 0
}

// EscapeError reports a malformed %-escape.
type EscapeError string

func (e EscapeError) Error() string {
	return "invalid URL escape " + strconv.Quote(string(e))
}

// InvalidHostError reports a character not allowed in a host name.
type InvalidHostError string

func (e InvalidHostError) Error() string {
	return "invalid character " + strconv.Quote(string(e)) + " in host name"
}

// shouldEscape reports whether c should be escaped when appearing in a
// URL string in the given part (RFC 3986).
func shouldEscape(c byte, mode encoding) bool {
	// §2.3 Unreserved characters (alphanum)
	if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' {
		return false
	}
	if mode == encodeHost || mode == encodeZone {
		// §3.2.2 Host allows sub-delims, and : [ ] for host:port and
		// [ipv6]:port; < > " are left alone (Parse rejects them).
		switch c {
		case '!', '$', '&', '\'', '(', ')', '*', '+', ',', ';', '=', ':', '[', ']', '<', '>', '"':
			return false
		}
	}
	switch c {
	case '-', '_', '.', '~': // §2.3 Unreserved characters (mark)
		return false
	case '$', '&', '+', ',', '/', ':', ';', '=', '?', '@': // §2.2 Reserved characters
		switch mode {
		case encodePath: // §3.3
			return c == '?'
		case encodePathSegment: // §3.3
			return c == '/' || c == ';' || c == ',' || c == '?'
		case encodeUserPassword: // §3.2.1
			return c == '@' || c == '/' || c == '?' || c == ':'
		case encodeQueryComponent: // §3.4
			return true
		case encodeFragment: // §4.1
			return false
		}
	}
	if mode == encodeFragment {
		switch c {
		case '!', '(', ')', '*':
			return false
		}
	}
	return true
}

// QueryUnescape converts each %AB into the byte 0xAB and '+' into ' '.
// It returns an error if any % is not followed by two hexadecimal
// digits.
func QueryUnescape(s string) (string, error) {
	return unescape(s, encodeQueryComponent)
}

// PathUnescape is QueryUnescape except that it does not unescape '+'.
func PathUnescape(s string) (string, error) {
	return unescape(s, encodePathSegment)
}

// unescape unescapes a string; the mode specifies which section of the
// URL string is being unescaped.
func unescape(s string, mode encoding) (string, error) {
	n := 0
	hasPlus := false
	for i := 0; i < len(s); {
		switch s[i] {
		case '%':
			n++
			if i+2 >= len(s) || !ishex(s[i+1]) || !ishex(s[i+2]) {
				e := s[i:]
				if len(e) > 3 {
					e = e[:3]
				}
				return "", EscapeError(e)
			}
			// in the host, %-encoding is only for non-ASCII bytes (and
			// %25 in IPv6 zones, RFC 6874)
			if mode == encodeHost && unhex(s[i+1]) < 8 && s[i:i+3] != "%25" {
				return "", EscapeError(s[i : i+3])
			}
			if mode == encodeZone {
				v := unhex(s[i+1])<<4 | unhex(s[i+2])
				if s[i:i+3] != "%25" && v != ' ' && shouldEscape(v, encodeHost) {
					return "", EscapeError(s[i : i+3])
				}
			}
			i += 3
		case '+':
			hasPlus = mode == encodeQueryComponent
			i++
		default:
			if (mode == encodeHost || mode == encodeZone) && s[i] < 0x80 && shouldEscape(s[i], mode) {
				return "", InvalidHostError(s[i : i+1])
			}
			i++
		}
	}
	if n == 0 && !hasPlus {
		return s, nil
	}
	plus := byte('+')
	if mode == encodeQueryComponent {
		plus = ' '
	}
	t := make([]byte, 0, len(s)-2*n)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '%':
			t = append(t, unhex(s[i+1])<<4|unhex(s[i+2]))
			i += 2
		case '+':
			t = append(t, plus)
		default:
			t = append(t, s[i])
		}
	}
	return string(t), nil
}

// QueryEscape escapes the string so it can be safely placed inside a URL
// query.
func QueryEscape(s string) string {
	return escape(s, encodeQueryComponent)
}

// PathEscape escapes the string so it can be safely placed inside a URL
// path segment, replacing special characters (including /) with %XX
// sequences as needed.
func PathEscape(s string) string {
	return escape(s, encodePathSegment)
}

func escape(s string, mode encoding) string {
	spaceCount, hexCount := 0, 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if shouldEscape(c, mode) {
			if c == ' ' && mode == encodeQueryComponent {
				spaceCount++
			} else {
				hexCount++
			}
		}
	}
	if spaceCount == 0 && hexCount == 0 {
		return s
	}
	t := make([]byte, 0, len(s)+2*hexCount)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == ' ' && mode == encodeQueryComponent:
			t = append(t, '+')
		case shouldEscape(c, mode):
			t = append(t, '%', upperhex[c>>4], upperhex[c&15])
		default:
			t = append(t, c)
		}
	}
	return string(t)
}

// A URL represents a parsed URL (technically, a URI reference):
//
//	[scheme:][//[userinfo@]host][/]path[?query][#fragment]
//
// Path is stored in decoded form; EscapedPath gives the encoded form.
type URL struct {
	Scheme      string
	Opaque      string    // encoded opaque data
	User        *Userinfo // username and password information
	Host        string    // host or host:port
	Path        string    // path (relative paths may omit leading slash)
	Fragment    string    // fragment for references, without '#'
	RawQuery    string    // encoded query values, without '?'
	RawPath     string    // encoded path hint (see EscapedPath)
	RawFragment string    // encoded fragment hint (see EscapedFragment)
	ForceQuery  bool      // append a query ('?') even if RawQuery is empty
	OmitHost    bool      // do not emit empty host (authority)
}

// User returns a Userinfo containing the provided username and no
// password set.
func User(username string) *Userinfo {
	return &Userinfo{username: username}
}

// UserPassword returns a Userinfo containing the provided username and
// password.
func UserPassword(username, password string) *Userinfo {
	return &Userinfo{username: username, password: password, passwordSet: true}
}

// The Userinfo type is an immutable encapsulation of username and
// password details for a URL.
type Userinfo struct {
	username    string
	password    string
	passwordSet bool
}

// Username returns the username. (GBC: u cannot be nil; Go returns ""
// for a nil *Userinfo.)
func (u *Userinfo) Username() string {
	return u.username
}

// Password returns the password in case it is set, and whether it is
// set.
func (u *Userinfo) Password() (string, bool) {
	return u.password, u.passwordSet
}

// String returns the encoded userinfo information in the standard form
// of "username[:password]".
func (u *Userinfo) String() string {
	s := escape(u.username, encodeUserPassword)
	if u.passwordSet {
		s += ":" + escape(u.password, encodeUserPassword)
	}
	return s
}

// getScheme splits rawURL of the form scheme:path; otherwise it returns
// "", rawURL.
func getScheme(rawURL string) (scheme, path string, err error) {
	for i := 0; i < len(rawURL); i++ {
		c := rawURL[i]
		switch {
		case 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z':
		// do nothing
		case '0' <= c && c <= '9' || c == '+' || c == '-' || c == '.':
			if i == 0 {
				return "", rawURL, nil
			}
		case c == ':':
			if i == 0 {
				return "", "", errors.New("missing protocol scheme")
			}
			return rawURL[:i], rawURL[i+1:], nil
		default:
			return "", rawURL, nil
		}
	}
	return "", rawURL, nil
}

// Parse parses a raw url into a URL structure. The url may be relative
// (a path, without a host) or absolute (starting with a scheme).
func Parse(rawURL string) (*URL, error) {
	u, frag, _ := strings.Cut(rawURL, "#")
	url, err := parse(u, false)
	if err != nil {
		return nil, &Error{Op: "parse", URL: u, Err: err}
	}
	if frag == "" {
		return url, nil
	}
	if err := url.setFragment(frag); err != nil {
		return nil, &Error{Op: "parse", URL: rawURL, Err: err}
	}
	return url, nil
}

// ParseRequestURI parses a raw url received in an HTTP request: an
// absolute URI or an absolute path, without a fragment.
func ParseRequestURI(rawURL string) (*URL, error) {
	url, err := parse(rawURL, true)
	if err != nil {
		return nil, &Error{Op: "parse", URL: rawURL, Err: err}
	}
	return url, nil
}

func parse(rawURL string, viaRequest bool) (*URL, error) {
	if stringContainsCTLByte(rawURL) {
		return nil, errors.New("net/url: invalid control character in URL")
	}
	if rawURL == "" && viaRequest {
		return nil, errors.New("empty url")
	}
	url := &URL{}
	if rawURL == "*" {
		url.Path = "*"
		return url, nil
	}
	// Split off possible leading "http:", "mailto:", etc.
	scheme, rest, err := getScheme(rawURL)
	if err != nil {
		return nil, err
	}
	url.Scheme = strings.ToLower(scheme)
	if strings.HasSuffix(rest, "?") && strings.Count(rest, "?") == 1 {
		url.ForceQuery = true
		rest = rest[:len(rest)-1]
	} else if i := strings.Index(rest, "?"); i >= 0 {
		url.RawQuery = rest[i+1:]
		rest = rest[:i]
	}
	if !strings.HasPrefix(rest, "/") {
		if url.Scheme != "" {
			// rootless paths are opaque (RFC 3986)
			url.Opaque = rest
			return url, nil
		}
		if viaRequest {
			return nil, errors.New("invalid URI for request")
		}
		segment, _, _ := strings.Cut(rest, "/")
		if strings.Contains(segment, ":") {
			return nil, errors.New("first path segment in URL cannot contain colon")
		}
	}
	if (url.Scheme != "" || !viaRequest && !strings.HasPrefix(rest, "///")) && strings.HasPrefix(rest, "//") {
		authority := rest[2:]
		rest = ""
		if i := strings.Index(authority, "/"); i >= 0 {
			rest = authority[i:]
			authority = authority[:i]
		}
		user, host, err := parseAuthority(url.Scheme, authority)
		if err != nil {
			return nil, err
		}
		url.User = user
		url.Host = host
	} else if url.Scheme != "" && strings.HasPrefix(rest, "/") {
		url.OmitHost = true
	}
	if err := url.setPath(rest); err != nil {
		return nil, err
	}
	return url, nil
}

func parseAuthority(scheme, authority string) (*Userinfo, string, error) {
	i := strings.LastIndex(authority, "@")
	hostPart := authority
	if i >= 0 {
		hostPart = authority[i+1:]
	}
	host, err := parseHost(scheme, hostPart)
	if err != nil {
		return nil, "", err
	}
	if i < 0 {
		return nil, host, nil
	}
	userinfo := authority[:i]
	if !validUserinfo(userinfo) {
		return nil, "", errors.New("net/url: invalid userinfo")
	}
	if !strings.Contains(userinfo, ":") {
		name, err := unescape(userinfo, encodeUserPassword)
		if err != nil {
			return nil, "", err
		}
		return User(name), host, nil
	}
	username, password, _ := strings.Cut(userinfo, ":")
	name, err := unescape(username, encodeUserPassword)
	if err != nil {
		return nil, "", err
	}
	pass, err := unescape(password, encodeUserPassword)
	if err != nil {
		return nil, "", err
	}
	return UserPassword(name, pass), host, nil
}

// parseHost parses host as an authority without user information: as
// host[:port].
func parseHost(scheme, host string) (string, error) {
	if open := strings.LastIndex(host, "["); open > 0 {
		return "", errors.New("invalid IP-literal")
	} else if open == 0 {
		// an IP-literal (RFC 3986, RFC 6874): "[fe80::1%25en0]:80"
		end := strings.LastIndex(host, "]")
		if end < 0 {
			return "", errors.New("missing ']' in host")
		}
		colonPort := host[end+1:]
		if !validOptionalPort(colonPort) {
			return "", fmt.Errorf("invalid port %q after host", colonPort)
		}
		port, err := unescape(colonPort, encodeHost)
		if err != nil {
			return "", err
		}
		hostname := host[1:end]
		unescaped := ""
		if zone := strings.Index(hostname, "%25"); zone >= 0 {
			h, err := unescape(hostname[:zone], encodeHost)
			if err != nil {
				return "", err
			}
			z, err := unescape(hostname[zone:], encodeZone)
			if err != nil {
				return "", err
			}
			unescaped = h + z
		} else {
			h, err := unescape(hostname, encodeHost)
			if err != nil {
				return "", err
			}
			unescaped = h
		}
		addr := unescaped
		if i := strings.Index(addr, "%"); i >= 0 {
			addr = addr[:i]
		}
		// only an IPv6 address may be enclosed in brackets
		if !strings.Contains(addr, ":") {
			if isIPv4(addr) {
				return "", errors.New("invalid IP-literal")
			}
			return "", errors.New("invalid host: ParseAddr(" + strconv.Quote(unescaped) + "): unable to parse IP")
		}
		if !validIPv6(addr) {
			return "", errors.New("invalid host: ParseAddr(" + strconv.Quote(unescaped) + "): invalid IPv6 address")
		}
		return "[" + unescaped + "]" + port, nil
	} else if i := strings.Index(host, ":"); i != -1 {
		last := strings.LastIndex(host, ":")
		if last != i && scheme != "http" && scheme != "https" {
			i = last
		}
		colonPort := host[i:]
		if !validOptionalPort(colonPort) {
			return "", fmt.Errorf("invalid port %q after host", colonPort)
		}
	}
	h, err := unescape(host, encodeHost)
	if err != nil {
		return "", err
	}
	return h, nil
}

// isIPv4 reports whether s is a dotted-decimal IPv4 address.
func isIPv4(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for i := range parts {
		p := parts[i]
		if p == "" || len(p) > 3 || len(p) > 1 && p[0] == '0' {
			return false
		}
		n := 0
		for j := 0; j < len(p); j++ {
			if p[j] < '0' || p[j] > '9' {
				return false
			}
			n = n*10 + int(p[j]-'0')
		}
		if n > 255 {
			return false
		}
	}
	return true
}

// validIPv6 reports whether s is an IPv6 address (possibly ending in an
// IPv4 address).
func validIPv6(s string) bool {
	groups := 0
	ellipsis := false
	rest := s
	if strings.HasPrefix(rest, "::") {
		ellipsis = true
		rest = rest[2:]
		if rest == "" {
			return true
		}
	}
	for rest != "" {
		end := strings.Index(rest, ":")
		field := rest
		if end >= 0 {
			field = rest[:end]
		}
		if end < 0 && strings.Contains(field, ".") {
			if !isIPv4(field) {
				return false
			}
			groups += 2
			break
		}
		if field == "" || len(field) > 4 {
			return false
		}
		for j := 0; j < len(field); j++ {
			if !ishex(field[j]) {
				return false
			}
		}
		groups++
		if end < 0 {
			break
		}
		rest = rest[end+1:]
		if strings.HasPrefix(rest, ":") {
			if ellipsis {
				return false
			}
			ellipsis = true
			rest = rest[1:]
		} else if rest == "" {
			return false
		}
	}
	if ellipsis {
		return groups < 8
	}
	return groups == 8
}

// setPath sets Path and RawPath from the escaped path p; RawPath is set
// only when it differs from the default encoding of Path.
func (u *URL) setPath(p string) error {
	path, err := unescape(p, encodePath)
	if err != nil {
		return err
	}
	if escape(path, encodePath) == p {
		u.RawPath = ""
	} else {
		u.RawPath = p
	}
	u.Path = path
	return nil
}

// EscapedPath returns the escaped form of u.Path: u.RawPath when it is
// a valid escaping of u.Path, otherwise an escaping computed from Path.
func (u *URL) EscapedPath() string {
	if u.RawPath != "" && validEncoded(u.RawPath, encodePath) {
		p, err := unescape(u.RawPath, encodePath)
		if err == nil && p == u.Path {
			return u.RawPath
		}
	}
	if u.Path == "*" {
		return "*" // don't escape (Issue 11202)
	}
	return escape(u.Path, encodePath)
}

// validEncoded reports whether s is a valid encoded path or fragment.
func validEncoded(s string, mode encoding) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '!', '$', '&', '\'', '(', ')', '*', '+', ',', ';', '=', ':', '@', '[', ']', '%':
			// ok
		default:
			if shouldEscape(s[i], mode) {
				return false
			}
		}
	}
	return true
}

// setFragment is like setPath but for Fragment/RawFragment.
func (u *URL) setFragment(f string) error {
	frag, err := unescape(f, encodeFragment)
	if err != nil {
		return err
	}
	if escape(frag, encodeFragment) == f {
		u.RawFragment = ""
	} else {
		u.RawFragment = f
	}
	u.Fragment = frag
	return nil
}

// EscapedFragment returns the escaped form of u.Fragment.
func (u *URL) EscapedFragment() string {
	if u.RawFragment != "" && validEncoded(u.RawFragment, encodeFragment) {
		f, err := unescape(u.RawFragment, encodeFragment)
		if err == nil && f == u.Fragment {
			return u.RawFragment
		}
	}
	return escape(u.Fragment, encodeFragment)
}

// validOptionalPort reports whether port is either an empty string or
// matches /^:\d*$/.
func validOptionalPort(port string) bool {
	if port == "" {
		return true
	}
	if port[0] != ':' {
		return false
	}
	for i := 1; i < len(port); i++ {
		if port[i] < '0' || port[i] > '9' {
			return false
		}
	}
	return true
}

// String reassembles the URL into a valid URL string:
// scheme:opaque?query#fragment or scheme://userinfo@host/path?query#fragment.
func (u *URL) String() string {
	var buf []byte
	if u.Scheme != "" {
		buf = append(buf, u.Scheme...)
		buf = append(buf, ':')
	}
	if u.Opaque != "" {
		buf = append(buf, u.Opaque...)
	} else {
		if u.Scheme != "" || u.Host != "" || u.User != nil {
			if !(u.OmitHost && u.Host == "" && u.User == nil) {
				if u.Host != "" || u.Path != "" || u.User != nil {
					buf = append(buf, "//"...)
				}
				if u.User != nil {
					buf = append(buf, u.User.String()...)
					buf = append(buf, '@')
				}
				if u.Host != "" {
					buf = append(buf, escape(u.Host, encodeHost)...)
				}
			}
		}
		path := u.EscapedPath()
		if path != "" && path[0] != '/' && u.Host != "" {
			buf = append(buf, '/')
		}
		if len(buf) == 0 {
			// RFC 3986 §4.2: a first segment with a colon needs "./"
			segment, _, _ := strings.Cut(path, "/")
			if strings.Contains(segment, ":") {
				buf = append(buf, "./"...)
			}
		}
		buf = append(buf, path...)
	}
	if u.ForceQuery || u.RawQuery != "" {
		buf = append(buf, '?')
		buf = append(buf, u.RawQuery...)
	}
	if u.Fragment != "" {
		buf = append(buf, '#')
		buf = append(buf, u.EscapedFragment()...)
	}
	return string(buf)
}

// Redacted is like String but replaces any password with "xxxxx".
func (u *URL) Redacted() string {
	if u.User == nil {
		return u.String()
	}
	if _, has := u.User.Password(); !has {
		return u.String()
	}
	ru := &URL{Scheme: u.Scheme, Opaque: u.Opaque, User: UserPassword(u.User.Username(), "xxxxx"), Host: u.Host, Path: u.Path,
		Fragment: u.Fragment, RawQuery: u.RawQuery, RawPath: u.RawPath, RawFragment: u.RawFragment, ForceQuery: u.ForceQuery, OmitHost: u.OmitHost}
	return ru.String()
}

// Values maps a string key to a list of values. It is typically used for
// query parameters and form values. Keys are case-sensitive.
type Values map[string][]string

// Get gets the first value associated with the given key ("" if none).
func (v Values) Get(key string) string {
	vs, ok := v[key]
	if !ok || len(vs) == 0 {
		return ""
	}
	return vs[0]
}

// Set sets the key to value. It replaces any existing values.
//
//gbc:recv mut
func (v Values) Set(key, value string) {
	v[key] = []string{value}
}

// Add adds the value to key. It appends to any existing values
// associated with key.
//
//gbc:recv mut
func (v Values) Add(key, value string) {
	k := key + "" // (GBC: the translator needs a local key to append in place)
	v[k] = append(v[k], value)
}

// Del deletes the values associated with key.
//
//gbc:param key=ref
//gbc:recv mut
func (v Values) Del(key string) {
	delete(v, key)
}

// Has checks whether a given key is set.
func (v Values) Has(key string) bool {
	_, ok := v[key]
	return ok
}

// ParseQuery parses the URL-encoded query string and returns a map
// listing the values specified for each key. It always returns a
// non-nil map containing all the valid query parameters found; err
// describes the first decoding error encountered, if any.
func ParseQuery(query string) (Values, error) {
	m := make(Values)
	err := parseQuery(m, query)
	return m, err
}

const maxParams = 10000

func parseQuery(m Values, query string) error {
	if strings.Count(query, "&")+1 > maxParams {
		return errors.New("number of URL query parameters exceeded limit")
	}
	var err error
	for query != "" {
		var key string
		key, query, _ = strings.Cut(query, "&")
		if strings.Contains(key, ";") {
			err = errors.New("invalid semicolon separator in query")
			continue
		}
		if key == "" {
			continue
		}
		k, value, _ := strings.Cut(key, "=")
		k1, err1 := QueryUnescape(k)
		if err1 != nil {
			if err == nil {
				err = err1
			}
			continue
		}
		v1, err1 := QueryUnescape(value)
		if err1 != nil {
			if err == nil {
				err = err1
			}
			continue
		}
		m[k1] = append(m[k1], v1)
	}
	return err
}

// Encode encodes the values into "URL encoded" form ("bar=baz&foo=quux")
// sorted by key.
func (v Values) Encode() string {
	if len(v) == 0 {
		return ""
	}
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var buf []byte
	for _, k := range keys {
		keyEscaped := QueryEscape(k)
		vs := v[k]
		for _, s := range vs {
			if len(buf) > 0 {
				buf = append(buf, '&')
			}
			buf = append(buf, keyEscaped...)
			buf = append(buf, '=')
			buf = append(buf, QueryEscape(s)...)
		}
	}
	return string(buf)
}

// resolvePath applies special path segments from refs and applies
// them to base, per RFC 3986.
func resolvePath(base, ref string) string {
	var full string
	if ref == "" {
		full = base
	} else if ref[0] != '/' {
		i := strings.LastIndex(base, "/")
		full = base[:i+1] + ref
	} else {
		full = ref
	}
	if full == "" {
		return ""
	}

	var (
		elem string
		dst  strings.Builder
	)
	first := true
	remaining := full
	// We want to return a leading '/', so write it now.
	dst.WriteByte('/')
	found := true
	for found {
		elem, remaining, found = strings.Cut(remaining, "/")
		if elem == "." {
			first = false
			// drop
			continue
		}

		if elem == ".." {
			// Ignore the leading '/' we already wrote.
			str := dst.String()[1:]
			index := strings.LastIndexByte(str, '/')

			dst.Reset()
			dst.WriteByte('/')
			if index == -1 {
				first = true
			} else {
				dst.WriteString(str[:index])
			}
		} else {
			if !first {
				dst.WriteByte('/')
			}
			dst.WriteString(elem)
			first = false
		}
	}

	if elem == "." || elem == ".." {
		dst.WriteByte('/')
	}

	// We wrote an initial '/', but we don't want two.
	r := dst.String()
	if len(r) > 1 && r[1] == '/' {
		r = r[1:]
	}
	return r
}

// Parse parses a [URL] in the context of the receiver. The provided URL
// may be relative or absolute. Parse returns nil, err on parse
// failure, otherwise its return value is the same as [URL.ResolveReference].
func (u *URL) Parse(ref string) (*URL, error) {
	refURL, err := Parse(ref)
	if err != nil {
		return nil, err
	}
	u.resolve(refURL)
	return refURL, nil
}

// ResolveReference resolves a URI reference to an absolute URI from
// an absolute base URI u, per RFC 3986 Section 5.2. The URI reference
// may be relative or absolute. ResolveReference always returns a new
// [URL] instance, even if the returned URL is identical to either the
// base or reference. If ref is an absolute URL, then ResolveReference
// ignores base and returns a copy of ref.
func (u *URL) ResolveReference(ref *URL) *URL {
	url := copyURL(ref)
	u.resolve(url)
	return url
}

// copyURL returns a copy of u (Go's *u; the Userinfo is copied too).
//
//gbc:param u=ref
func copyURL(u *URL) *URL {
	u2 := &URL{
		Scheme:      u.Scheme + "",
		Opaque:      u.Opaque + "",
		Host:        u.Host + "",
		Path:        u.Path + "",
		RawPath:     u.RawPath + "",
		OmitHost:    u.OmitHost,
		ForceQuery:  u.ForceQuery,
		RawQuery:    u.RawQuery + "",
		Fragment:    u.Fragment + "",
		RawFragment: u.RawFragment + "",
	}
	if u.User != nil {
		u2.User = copyUserinfo(u.User)
	}
	return u2
}

//gbc:param u=ref
func copyUserinfo(u *Userinfo) *Userinfo {
	return &Userinfo{username: u.username + "", password: u.password + "", passwordSet: u.passwordSet}
}

// resolve is ResolveReference's body: url (a copy of the reference)
// resolved against u in place.
func (u *URL) resolve(url *URL) {
	refScheme := url.Scheme != ""
	if !refScheme {
		url.Scheme = u.Scheme + ""
	}
	if refScheme || url.Host != "" || url.User != nil {
		// The "absoluteURI" or "net_path" cases.
		// We can ignore the error from setPath since we know we provided a
		// validly-escaped path.
		url.setPath(resolvePath(url.EscapedPath(), ""))
		return
	}
	if url.Opaque != "" {
		url.User = nil
		url.Host = ""
		url.Path = ""
		return
	}
	if url.Path == "" && !url.ForceQuery && url.RawQuery == "" {
		url.RawQuery = u.RawQuery + ""
		if url.Fragment == "" {
			url.Fragment = u.Fragment + ""
			url.RawFragment = u.RawFragment + ""
		}
	}
	if url.Path == "" && u.Opaque != "" {
		url.Opaque = u.Opaque + ""
		url.User = nil
		url.Host = ""
		url.Path = ""
		return
	}
	// The "abs_path" or "rel_path" cases.
	url.Host = u.Host + ""
	if u.User != nil {
		url.User = copyUserinfo(u.User)
	} else {
		url.User = nil
	}
	url.setPath(resolvePath(u.EscapedPath(), url.EscapedPath()))
}

// IsAbs reports whether the URL is absolute (has a non-empty scheme).
func (u *URL) IsAbs() bool {
	return u.Scheme != ""
}

// Query parses RawQuery and returns the corresponding values, silently
// discarding malformed value pairs.
func (u *URL) Query() Values {
	v, _ := ParseQuery(u.RawQuery)
	return v
}

// RequestURI returns the encoded path?query or opaque?query string that
// would be used in an HTTP request for u.
func (u *URL) RequestURI() string {
	result := u.Opaque
	if result == "" {
		result = u.EscapedPath()
		if result == "" {
			result = "/"
		}
	} else if strings.HasPrefix(result, "//") {
		result = u.Scheme + ":" + result
	}
	if u.ForceQuery || u.RawQuery != "" {
		result += "?" + u.RawQuery
	}
	return result
}

// Hostname returns u.Host, stripping any valid port number and the
// brackets of an IPv6 literal.
func (u *URL) Hostname() string {
	host, _ := splitHostPort(u.Host)
	return host
}

// Port returns the port part of u.Host, without the leading colon ("" if
// there is no valid numeric port).
func (u *URL) Port() string {
	_, port := splitHostPort(u.Host)
	return port
}

func splitHostPort(hostPort string) (string, string) {
	host := hostPort
	port := ""
	colon := strings.LastIndex(host, ":")
	tail := ""
	if colon != -1 {
		tail = host[colon:]
	}
	if colon != -1 && validOptionalPort(tail) {
		port = host[colon+1:]
		host = host[:colon]
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	return host, port
}

// validUserinfo reports whether s is a valid userinfo string per RFC
// 3986 §3.2.1 (and '@', which Go allows).
func validUserinfo(s string) bool {
	for _, r := range s {
		if 'A' <= r && r <= 'Z' || 'a' <= r && r <= 'z' || '0' <= r && r <= '9' {
			continue
		}
		switch r {
		case '-', '.', '_', ':', '~', '!', '$', '&', '\'', '(', ')', '*', '+', ',', ';', '=', '%', '@':
			continue
		default:
			return false
		}
	}
	return true
}

// stringContainsCTLByte reports whether s contains any ASCII control
// character.
func stringContainsCTLByte(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b < ' ' || b == 0x7f {
			return true
		}
	}
	return false
}
