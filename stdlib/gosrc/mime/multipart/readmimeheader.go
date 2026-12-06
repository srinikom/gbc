// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package multipart

// GBC (M75 T4): net/textproto's header reader, copied from its GBC
// port (stdlib/gosrc/net/textproto/reader.go; Go reaches it through
// go:linkname): readMIMEHeader and the functions it calls, over the
// Reader's bufio.Reader.

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"math"
	"net/textproto"
)

// errMessageTooLarge is textproto's (multipart maps it to
// ErrMessageTooLarge by its message).
var errMessageTooLarge = errors.New("message too large")

const toLower = 'a' - 'A'

// readLineSlice reads a single line from br,
// up to lim bytes long (or unlimited if lim is less than 0),
// eliding the final \r or \r\n from the returned line (an owned copy).
func readLineSlice(br *bufio.Reader, lim int64) ([]byte, error) {
	var line []byte
	for {
		l, more, err := br.ReadLine()
		if err != nil {
			return nil, err
		}
		if lim >= 0 && int64(len(line))+int64(len(l)) > lim {
			return nil, errMessageTooLarge
		}
		line = append(line, l...)
		if !more {
			break
		}
	}
	if line == nil {
		line = []byte{}
	}
	return line, nil
}

// trim returns s with leading and trailing spaces and tabs removed.
// It does not assume Unicode or UTF-8.
func trim(s []byte) []byte {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	n := len(s) - 1
	for n >= i && (s[n] == ' ' || s[n] == '\t') {
		n--
	}
	return append([]byte{}, s[i:n+1]...)
}

// readContinuedLineSlice reads continued lines from br, returning a
// byte slice with all lines. The validateFirstLine function is run on
// the first read line, and if it returns an error then this error is
// returned from readContinuedLineSlice. It reads up to lim bytes of
// data (or unlimited if lim is less than 0). validate selects the
// function: 0 noValidation, 1 mustHaveFieldNameColon (GBC: Go passes
// the function).
func readContinuedLineSlice(br *bufio.Reader, lim int64, validate int) ([]byte, error) {
	// Read the first line.
	line, err := readLineSlice(br, lim)
	if err != nil {
		return nil, err
	}
	if len(line) == 0 { // blank line - no continuation
		return line, nil
	}

	if validate == 1 {
		if err := mustHaveFieldNameColon(line); err != nil {
			return nil, err
		}
	}

	buf := trim(line)

	if lim < 0 {
		lim = math.MaxInt64
	}
	lim -= int64(len(buf))

	// Read continuation lines.
	for skipSpace(br) > 0 {
		buf = append(buf, ' ')
		if int64(len(buf)) >= lim {
			return nil, errMessageTooLarge
		}
		line, err := readLineSlice(br, lim-int64(len(buf)))
		if err != nil {
			break
		}
		buf = append(buf, trim(line)...)
	}
	return buf, nil
}

// skipSpace skips br over all spaces and returns the number of bytes skipped.
func skipSpace(br *bufio.Reader) int {
	n := 0
	for {
		c, err := br.ReadByte()
		if err != nil {
			// Bufio will keep err until next read.
			break
		}
		if c != ' ' && c != '\t' {
			br.UnreadByte()
			break
		}
		n++
	}
	return n
}

// readMIMEHeader is a version of ReadMIMEHeader which takes a limit on the header size.
// It is called by the mime/multipart package.
func readMIMEHeader(br *bufio.Reader, maxMemory, maxHeaders int64) (textproto.MIMEHeader, error) {
	hint := upcomingHeaderKeys(br)
	if hint > 1000 {
		hint = 1000 // set a cap to avoid overallocation
	}

	m := make(textproto.MIMEHeader, hint)

	// Account for 400 bytes of overhead for the MIMEHeader, plus 200 bytes per entry.
	// Benchmarking map creation as of go1.20, a one-entry MIMEHeader is 416 bytes and large
	// MIMEHeaders average about 200 bytes per entry.
	maxMemory -= 400
	const mapEntryOverhead = 200

	// The first line cannot start with a leading space.
	if buf, err := br.Peek(1); err == nil && (buf[0] == ' ' || buf[0] == '\t') {
		const errorLimit = 80 // arbitrary limit on how much of the line we'll quote
		line, err := readLineSlice(br, errorLimit)
		if err != nil {
			return m, err
		}
		return m, textproto.ProtocolError("malformed MIME header initial line: " + string(line))
	}

	for {
		kv, err := readContinuedLineSlice(br, maxMemory, 1)
		if len(kv) == 0 {
			return m, err
		}

		// Key ends at first colon.
		i := bytes.IndexByte(kv, ':')
		if i < 0 {
			return m, textproto.ProtocolError("malformed MIME header line: " + string(kv))
		}
		key, ok := canonicalMIMEHeaderKey(kv[:i]) // in place, as Go's (the errors below show it)
		if !ok {
			return m, textproto.ProtocolError("malformed MIME header line: " + string(kv))
		}
		for _, c := range kv[i+1:] {
			if !validHeaderValueByte(c) {
				return m, textproto.ProtocolError("malformed MIME header line: " + string(kv))
			}
		}

		maxHeaders--
		if maxHeaders < 0 {
			return nil, errMessageTooLarge
		}

		// Skip initial spaces in value.
		value := string(bytes.TrimLeft(kv[i+1:], " \t"))

		_, seen := m[key]
		if !seen {
			maxMemory -= int64(len(key))
			maxMemory -= mapEntryOverhead
		}
		maxMemory -= int64(len(value))
		if maxMemory < 0 {
			return m, errMessageTooLarge
		}
		m[key] = append(m[key], value)

		if err != nil {
			return m, err
		}
	}
}

// upcomingHeaderKeys returns an approximation of the number of keys
// that will be in this header. If it gets confused, it returns 0.
func upcomingHeaderKeys(br *bufio.Reader) (n int) {
	// Try to determine the 'hint' size.
	br.Peek(1) // force a buffer load if empty
	s := br.Buffered()
	if s == 0 {
		return
	}
	peek, _ := br.Peek(s)
	// GBC: offsets into peek (Go re-slices it with bytes.Cut)
	pos := 0
	for pos < len(peek) && n < 1000 {
		end := len(peek)
		next := len(peek)
		if i := bytes.IndexByte(peek[pos:], '\n'); i >= 0 {
			end, next = pos+i, pos+i+1
		}
		if end == pos || (end-pos == 1 && peek[pos] == '\r') {
			// Blank line separating headers from the body.
			break
		}
		c := peek[pos]
		pos = next
		if c == ' ' || c == '\t' {
			// Folded continuation of the previous line.
			continue
		}
		n++
	}
	return n
}

// mustHaveFieldNameColon ensures that, per RFC 7230, the
// field-name is on a single line, so the first line must
// contain a colon.
func mustHaveFieldNameColon(line []byte) error {
	if bytes.IndexByte(line, ':') < 0 {
		return textproto.ProtocolError(fmt.Sprintf("malformed MIME header: missing colon: %q", line))
	}
	return nil
}

// validHeaderFieldByte reports whether c is a valid byte in a header
// field name. RFC 7230 says:
//
//	header-field   = field-name ":" OWS field-value OWS
//	field-name     = token
//	tchar = "!" / "#" / "$" / "%" / "&" / "'" / "*" / "+" / "-" / "." /
//	        "^" / "_" / "`" / "|" / "~" / DIGIT / ALPHA
//	token = 1*tchar
func validHeaderFieldByte(c byte) bool {
	// mask is a 128-bit bitmap with 1s for allowed bytes,
	// so that the byte c can be tested with a shift and an and.
	// If c >= 128, then 1<<c and 1<<(c-64) will both be zero,
	// and this function will return false.
	const mask = 0 |
		(1<<(10)-1)<<'0' |
		(1<<(26)-1)<<'a' |
		(1<<(26)-1)<<'A' |
		1<<'!' |
		1<<'#' |
		1<<'$' |
		1<<'%' |
		1<<'&' |
		1<<'\'' |
		1<<'*' |
		1<<'+' |
		1<<'-' |
		1<<'.' |
		1<<'^' |
		1<<'_' |
		1<<'`' |
		1<<'|' |
		1<<'~'
	return ((uint64(1)<<c)&(mask&(1<<64-1)) |
		(uint64(1)<<(c-64))&(mask>>64)) != 0
}

// validHeaderValueByte reports whether c is a valid byte in a header
// field value. RFC 7230 says:
//
//	field-content  = field-vchar [ 1*( SP / HTAB ) field-vchar ]
//	field-vchar    = VCHAR / obs-text
//	obs-text       = %x80-FF
//
// RFC 5234 says:
//
//	HTAB           =  %x09
//	SP             =  %x20
//	VCHAR          =  %x21-7E
func validHeaderValueByte(c byte) bool {
	// mask is a 128-bit bitmap with 1s for allowed bytes,
	// so that the byte c can be tested with a shift and an and.
	// If c >= 128, then 1<<c and 1<<(c-64) will both be zero.
	// Since this is the obs-text range, we invert the mask to
	// create a bitmap with 1s for disallowed bytes.
	const mask = 0 |
		(1<<(0x7f-0x21)-1)<<0x21 | // VCHAR: %x21-7E
		1<<0x20 | // SP: %x20
		1<<0x09 // HTAB: %x09
	return ((uint64(1)<<c)&^(mask&(1<<64-1)) |
		(uint64(1)<<(c-64))&^(mask>>64)) == 0
}

// canonicalMIMEHeaderKey is like CanonicalMIMEHeaderKey but is
// allowed to mutate the provided byte slice before returning the
// string.
//
// For invalid inputs (if a contains spaces or non-token bytes), a
// is unchanged and a string copy is returned.
//
// ok is true if the header key contains only valid characters and spaces.
// ReadMIMEHeader accepts header keys containing spaces, but does not
// canonicalize them.
func canonicalMIMEHeaderKey(a []byte) (_ string, ok bool) {
	if len(a) == 0 {
		return "", false
	}

	// See if a looks like a header key. If not, return it unchanged.
	noCanon := false
	for _, c := range a {
		if validHeaderFieldByte(c) {
			continue
		}
		// Don't canonicalize.
		if c == ' ' {
			// We accept invalid headers with a space before the
			// colon, but must not canonicalize them.
			// See https://go.dev/issue/34540.
			noCanon = true
			continue
		}
		return string(a), false
	}
	if noCanon {
		return string(a), true
	}

	upper := true
	for i := 0; i < len(a); i++ { // GBC: a is written in the loop
		c := a[i]
		// Canonicalize: first letter upper case
		// and upper case after each dash.
		// (Host, User-Agent, If-Modified-Since).
		// MIME headers are ASCII only, so no Unicode issues.
		if upper && 'a' <= c && c <= 'z' {
			c -= toLower
		} else if !upper && 'A' <= c && c <= 'Z' {
			c += toLower
		}
		a[i] = c
		upper = c == '-' // for next time
	}
	return string(a), true
}
