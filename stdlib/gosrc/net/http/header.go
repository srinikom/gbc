// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package http

import (
	"io"
	"sort"
	"strings"
	"time"
)

// TimeFormat is the time format to use when generating times in HTTP
// headers. It is like [time.RFC1123] but hard-codes GMT as the time
// zone. The time being formatted must be in UTC for Format to
// generate the correct format.
//
// For parsing this time format, see [ParseTime].
const TimeFormat = "Mon, 02 Jan 2006 15:04:05 GMT"

var timeFormats = []string{
	TimeFormat,
	time.RFC850,
	time.ANSIC,
}

// ParseTime parses a time header (such as the Date: header),
// trying each of the three formats allowed by HTTP/1.1:
// [TimeFormat], [time.RFC850], and [time.ANSIC].
func ParseTime(text string) (t time.Time, err error) {
	for _, layout := range timeFormats {
		t, err = time.Parse(layout, text)
		if err == nil {
			return
		}
	}
	return
}

// A Header represents the key-value pairs in an HTTP header. The keys
// should be in canonical form, as returned by CanonicalHeaderKey.
type Header map[string][]string

// Add adds the key, value pair to the header. It appends to any
// existing values associated with key. The key is case insensitive; it
// is canonicalized by CanonicalHeaderKey.
//
//gbc:recv mut
func (h Header) Add(key, value string) {
	k := CanonicalHeaderKey(key)
	h[k] = append(h[k], value)
}

// Set sets the header entries associated with key to the single element
// value. It replaces any existing values associated with key.
//
//gbc:recv mut
func (h Header) Set(key, value string) {
	h[CanonicalHeaderKey(key)] = []string{value}
}

// Get gets the first value associated with the given key ("" if there
// are none). The key is canonicalized; use the map directly for a key
// that is not canonical.
func (h Header) Get(key string) string {
	v, ok := h[CanonicalHeaderKey(key)]
	if !ok || len(v) == 0 {
		return ""
	}
	return v[0]
}

// Values returns all values associated with the given key (a copy in
// GBC: Go returns the map's slice).
func (h Header) Values(key string) []string {
	v, ok := h[CanonicalHeaderKey(key)]
	if !ok {
		return nil
	}
	out := make([]string, 0, len(v))
	for _, s := range v {
		out = append(out, s)
	}
	return out
}

// Del deletes the values associated with key.
//
//gbc:param key=ref
//gbc:recv mut
func (h Header) Del(key string) {
	delete(h, CanonicalHeaderKey(key))
}

// has reports whether h has the (canonical) key k.
func (h Header) has(k string) bool {
	_, ok := h[k]
	return ok
}

// Clone returns a copy of h, or nil if h is empty. (Go returns nil only
// for a nil h; the translator rejects comparing a receiver with nil since
// M61, and an empty map is not told apart from nil here.)
func (h Header) Clone() Header {
	if len(h) == 0 {
		return nil
	}
	h2 := make(Header, len(h))
	for k, vv := range h {
		vv2 := make([]string, 0, len(vv))
		for _, s := range vv {
			vv2 = append(vv2, s)
		}
		h2[k] = vv2
	}
	return h2
}

// sortedKeys returns h's keys in sorted order.
func (h Header) sortedKeys() []string {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// appendHeader appends h in wire format, keys sorted, values with
// newlines replaced by spaces and leading and trailing white space
// removed (Go's Header.Write), skipping the keys in skip and keys that
// are not valid header field names (Go drops them).
func appendHeader(b []byte, h Header, skip []string) []byte {
	keys := h.sortedKeys()
	for _, k := range keys {
		if contains(skip, k) || !validHeaderFieldName(k) {
			continue
		}
		b = appendHeaderValues(b, k, h[k])
	}
	return b
}

// appendHeaderValues appends one "key: value" line per value.
func appendHeaderValues(b []byte, k string, vv []string) []byte {
	for _, v := range vv {
		s := strings.ReplaceAll(v, "\r", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		s = trimString(s)
		b = append(b, k...)
		b = append(b, ": "...)
		b = append(b, s...)
		b = append(b, "\r\n"...)
	}
	return b
}

// trimString is textproto.TrimString: s without leading and trailing
// ASCII space, tab, CR and LF.
func trimString(s string) string {
	for len(s) > 0 && isASCIISpace(s[0]) {
		s = s[1:]
	}
	for len(s) > 0 && isASCIISpace(s[len(s)-1]) {
		s = s[:len(s)-1]
	}
	return s
}

func isASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// validHeaderFieldName is httpguts.ValidHeaderFieldName: a non-empty
// token.
func validHeaderFieldName(v string) bool {
	if len(v) == 0 {
		return false
	}
	for i := 0; i < len(v); i++ {
		if !validHeaderFieldByte(v[i]) {
			return false
		}
	}
	return true
}

// Write writes a header in wire format: keys sorted, one line per
// value, newlines in values replaced by spaces and surrounding white
// space removed; keys that are not valid field names are dropped.
func (h Header) Write(w io.Writer) error {
	return writeAll(w, appendHeader(nil, h, nil))
}

// WriteSubset writes a header in wire format. If exclude is not nil,
// keys where exclude[key] == true are not written. Keys are not
// canonicalized before checking the exclude map.
func (h Header) WriteSubset(w io.Writer, exclude map[string]bool) error {
	var b []byte
	keys := h.sortedKeys()
	for _, k := range keys {
		if exclude[k] || !validHeaderFieldName(k) {
			continue
		}
		b = appendHeaderValues(b, k, h[k])
	}
	return writeAll(w, b)
}

// writeAll writes b to w unless it is empty (Go writes nothing for an
// empty header).
func writeAll(w io.Writer, b []byte) error {
	if len(b) == 0 {
		return nil
	}
	_, err := w.Write(b)
	return err
}

func contains(list []string, s string) bool {
	for i := range list {
		if list[i] == s {
			return true
		}
	}
	return false
}

// CanonicalHeaderKey returns the canonical format of the header key s:
// the first letter and any letter following a hyphen upper case, the
// rest lower case ("accept-encoding" becomes "Accept-Encoding"). A key
// containing a space or an invalid header field byte is returned
// unchanged.
func CanonicalHeaderKey(s string) string {
	upper := true
	ok := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !validHeaderFieldByte(c) {
			return s
		}
		if upper && 'a' <= c && c <= 'z' || !upper && 'A' <= c && c <= 'Z' {
			ok = false
		}
		upper = c == '-'
	}
	if ok {
		return s
	}
	b := []byte(s)
	upper = true
	for i := 0; i < len(b); i++ {
		c := b[i]
		if upper && 'a' <= c && c <= 'z' {
			c -= 'a' - 'A'
		} else if !upper && 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
		upper = c == '-'
	}
	return string(b)
}

// validHeaderFieldByte reports whether c is a valid byte in a header
// field name (RFC 7230 token characters).
func validHeaderFieldByte(c byte) bool {
	if c >= 0x80 {
		return false
	}
	if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' {
		return true
	}
	switch c {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	}
	return false
}
