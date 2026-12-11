// Adapted from Go's net/http (Copyright 2009 The Go Authors; BSD
// license): request, response and client helpers (M99 T9,
// docs/design/0078-os-net-http-slog-coverage.md): basic
// authentication, Response.Location, NewRequestWithContext, PostForm,
// ProtocolError.Is and the connection-pool no-ops.

package http

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/url"
	"strings"
)

// BasicAuth returns the username and password provided in the request's
// Authorization header, if the request uses HTTP Basic Authentication.
// See RFC 2617, Section 2.
func (r *Request) BasicAuth() (username, password string, ok bool) {
	auth := r.Header.Get("Authorization")
	if auth == "" {
		return "", "", false
	}
	return parseBasicAuth(auth)
}

// parseBasicAuth parses an HTTP Basic Authentication string.
// "Basic QWxhZGRpbjpvcGVuIHNlc2FtZQ==" returns ("Aladdin", "open sesame", true).
func parseBasicAuth(auth string) (username, password string, ok bool) {
	const prefix = "Basic "
	// Case insensitive prefix match. See Issue 22736.
	if len(auth) < len(prefix) || !asciiEqualFold(auth[:len(prefix)], prefix) {
		return "", "", false
	}
	c, err := base64.StdEncoding.DecodeString(auth[len(prefix):])
	if err != nil {
		return "", "", false
	}
	cs := string(c)
	username, password, ok = strings.Cut(cs, ":")
	if !ok {
		return "", "", false
	}
	return username, password, true
}

// asciiEqualFold is internal/ascii.EqualFold: s and t equal under ASCII
// case folding.
func asciiEqualFold(s, t string) bool {
	if len(s) != len(t) {
		return false
	}
	for i := 0; i < len(s); i++ {
		a, b := s[i], t[i]
		if 'A' <= a && a <= 'Z' {
			a += 'a' - 'A'
		}
		if 'A' <= b && b <= 'Z' {
			b += 'a' - 'A'
		}
		if a != b {
			return false
		}
	}
	return true
}

// SetBasicAuth sets the request's Authorization header to use HTTP
// Basic Authentication with the provided username and password.
//
// With HTTP Basic Authentication the provided username and password
// are not encrypted. It should generally only be used in an HTTPS
// request.
//
// The username may not contain a colon. Some protocols may impose
// additional requirements on pre-escaping the username and
// password. For instance, when used with OAuth2, both arguments must
// be URL encoded first with [url.QueryEscape].
func (r *Request) SetBasicAuth(username, password string) {
	r.Header.Set("Authorization", "Basic "+basicAuth(username, password))
}

// See 2 (end of page 4) https://www.ietf.org/rfc/rfc2617.txt
// "To receive authorization, the client sends the userid and password,
// separated by a single colon (":") character, within a base64
// encoded string in the credentials."
// It is not meant to be urlencoded.
func basicAuth(username, password string) string {
	auth := username + ":" + password
	return base64.StdEncoding.EncodeToString([]byte(auth))
}

// ErrNoLocation is returned by the [Response.Location] method
// when no Location header is present.
var ErrNoLocation = errors.New("http: no Location header in response")

// Location returns the URL of the response's "Location" header,
// if present. Relative redirects are resolved relative to
// the request that was sent (Go's [Response.Request]). [ErrNoLocation]
// is returned if no Location header is present.
func (r *Response) Location() (*url.URL, error) {
	lv := r.Header.Get("Location")
	if lv == "" {
		return nil, ErrNoLocation
	}
	if r.reqURL != nil {
		return r.reqURL.Parse(lv)
	}
	return url.Parse(lv)
}

// NewRequestWithContext returns a new [Request] given a method, URL,
// and optional body, with the request's context ctx (Go's
// NewRequestWithContext; the body is read into memory now, as
// NewRequest's).
func NewRequestWithContext(ctx context.Context, method, url string, body io.Reader) (*Request, error) {
	if ctx == nil {
		return nil, errors.New("net/http: nil Context")
	}
	req, err := NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}
	req.ctx = ctx
	return req, nil
}

// PostForm issues a POST to the specified URL, with data's keys and
// values URL-encoded as the request body, with [DefaultClient].
func PostForm(url string, data url.Values) (*Response, error) {
	return DefaultClient.PostForm(url, data)
}

// PostForm issues a POST to the specified URL, with data's keys and
// values URL-encoded as the request body.
//
// The Content-Type header is set to application/x-www-form-urlencoded.
func (c *Client) PostForm(url string, data url.Values) (*Response, error) {
	return c.Post(url, "application/x-www-form-urlencoded", strings.NewReader(data.Encode()))
}

// CloseIdleConnections closes any connections on its [Transport] which
// were previously connected from previous requests but are now sitting
// idle in a "keep-alive" state. GBC's client keeps no idle connections
// (one connection per request, 0050 decision 11): it does nothing.
func (c *Client) CloseIdleConnections() {}

// Is lets http.ErrNotSupported match errors.ErrUnsupported. GBC
// declares neither (no ResponseController or Push support, M101), so no
// ProtocolError matches: Is reports false, as Go's does for every
// other ProtocolError.
func (pe *ProtocolError) Is(err error) bool {
	return false
}

// ErrSkipAltProtocol is a sentinel error value defined by
// Transport.RegisterProtocol.
var ErrSkipAltProtocol = errors.New("net/http: skip alternate protocol")
