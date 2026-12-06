// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textproto

// GBC (M75 T2): Go's Reader methods as functions of the bufio.Reader
// the GBC Reader owns (reader_gbc.go calls them); lines are returned
// as owned copies; the dot reader decodes the whole block at once;
// canonicalMIMEHeaderKey does not intern common keys (Go's
// commonHeader is an allocation optimization).

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"
)

// TODO: This should be a distinguishable error (ErrMessageTooLarge)
// to allow mime/multipart to detect it.
var errMessageTooLarge = errors.New("message too large")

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

func readCodeLine(br *bufio.Reader, expectCode int) (code int, continued bool, message string, err error) {
	l, err := readLineSlice(br, -1)
	if err != nil {
		return
	}
	return parseCodeLine(string(l), expectCode)
}

func parseCodeLine(line string, expectCode int) (code int, continued bool, message string, err error) {
	if len(line) < 4 || line[3] != ' ' && line[3] != '-' {
		err = ProtocolError("short response: " + line)
		return
	}
	continued = line[3] == '-'
	code, err = strconv.Atoi(line[0:3])
	if err != nil || code < 100 {
		err = ProtocolError("invalid response code: " + line)
		return
	}
	message = line[4:]
	if 1 <= expectCode && expectCode < 10 && code/100 != expectCode ||
		10 <= expectCode && expectCode < 100 && code/10 != expectCode ||
		100 <= expectCode && expectCode < 1000 && code != expectCode {
		err = &Error{code, message}
	}
	return
}

func readCodeLineOnly(br *bufio.Reader, expectCode int) (code int, message string, err error) {
	code, continued, message, err := readCodeLine(br, expectCode)
	if err == nil && continued {
		err = ProtocolError("unexpected multi-line response: " + message)
	}
	return
}

func readResponse(br *bufio.Reader, expectCode int) (code int, message string, err error) {
	code, continued, first, err := readCodeLine(br, expectCode)
	multi := continued
	var messageBuilder strings.Builder
	messageBuilder.WriteString(first)
	for continued {
		l, err := readLineSlice(br, -1)
		if err != nil {
			return 0, "", err
		}
		line := string(l)

		var code2 int
		var moreMessage string
		code2, continued, moreMessage, err = parseCodeLine(line, 0)
		if err != nil || code2 != code {
			messageBuilder.WriteByte('\n')
			messageBuilder.WriteString(strings.TrimRight(line, "\r\n"))
			continued = true
			continue
		}
		messageBuilder.WriteByte('\n')
		messageBuilder.WriteString(moreMessage)
	}
	message = messageBuilder.String()
	if err != nil && multi && message != "" {
		// replace one line error message with all lines (full message)
		err = &Error{code, message}
	}
	return
}

// readDot decodes a dot-encoded block from br (Go's dotReader.Read,
// run to the end): the decoded bytes, and io.ErrUnexpectedEOF (or the
// read error) if the block ends early.
func readDot(br *bufio.Reader) ([]byte, error) {
	// Run data through a simple state machine to
	// elide leading dots, rewrite trailing \r\n into \n,
	// and detect ending .\r\n line.
	const (
		stateBeginLine = iota // beginning of line; initial state; must be zero
		stateDot              // read . at beginning of line
		stateDotCR            // read .\r at beginning of line
		stateCR               // read \r (possibly at end of line)
		stateData             // reading data in middle of line
		stateEOF              // reached .\r\n end marker line
	)
	b := []byte{}
	var err error
	state := stateBeginLine
	for state != stateEOF {
		var c byte
		c, err = br.ReadByte()
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			break
		}
		switch state {
		case stateBeginLine:
			if c == '.' {
				state = stateDot
				continue
			}
			if c == '\r' {
				state = stateCR
				continue
			}
			state = stateData

		case stateDot:
			if c == '\r' {
				state = stateDotCR
				continue
			}
			if c == '\n' {
				state = stateEOF
				continue
			}
			state = stateData

		case stateDotCR:
			if c == '\n' {
				state = stateEOF
				continue
			}
			// Not part of .\r\n.
			// Consume leading dot and emit saved \r.
			br.UnreadByte()
			c = '\r'
			state = stateData

		case stateCR:
			if c == '\n' {
				state = stateBeginLine
				break
			}
			// Not part of \r\n. Emit saved \r
			br.UnreadByte()
			c = '\r'
			state = stateData

		case stateData:
			if c == '\r' {
				state = stateCR
				continue
			}
			if c == '\n' {
				state = stateBeginLine
			}
		}
		b = append(b, c)
	}
	return b, err
}

// dotBytes is the io.Reader DotReader returns (GBC): the decoded
// block and the error that ended it, behind a mutex (Read takes a
// shared receiver).
type dotBytes struct {
	mu sync.Mutex //gbc:guards s
	s  dotState
}

type dotState struct {
	data []byte
	pos  int
	err  error
}

func newDotBytes(data []byte, err error) *dotBytes {
	return &dotBytes{s: dotState{data: data, err: err}}
}

// Read returns the decoded bytes, then the block's error (once), then
// io.EOF.
func (d *dotBytes) Read(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.s.pos < len(d.s.data) {
		n := copy(p, d.s.data[d.s.pos:])
		d.s.pos += n
		return n, nil
	}
	if d.s.err != nil {
		return 0, d.s.takeErr()
	}
	return 0, io.EOF
}

// takeErr returns the block's error once.
func (s *dotState) takeErr() error {
	//gbc:take
	err := s.err
	s.err = nil
	return err
}

// readDotLines reads a dot-encoding and returns a slice
// containing the decoded lines, with the final \r\n or \n elided from each.
func readDotLines(br *bufio.Reader) ([]string, error) {
	// We could use ReadDotBytes and then Split it,
	// but reading a line at a time avoids needing a
	// large contiguous block of memory and is simpler.
	var v []string
	var err error
	for {
		var l []byte
		l, err = readLineSlice(br, -1)
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			break
		}
		line := string(l)

		// Dot by itself marks end; otherwise cut one dot.
		if len(line) > 0 && line[0] == '.' {
			if len(line) == 1 {
				break
			}
			line = line[1:]
		}
		v = append(v, line)
	}
	return v, err
}

// readMIMEHeader is a version of ReadMIMEHeader which takes a limit on the header size.
// It is called by the mime/multipart package.
func readMIMEHeader(br *bufio.Reader, maxMemory, maxHeaders int64) (MIMEHeader, error) {
	hint := upcomingHeaderKeys(br)
	if hint > 1000 {
		hint = 1000 // set a cap to avoid overallocation
	}

	m := make(MIMEHeader, hint)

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
		return m, ProtocolError("malformed MIME header initial line: " + string(line))
	}

	for {
		kv, err := readContinuedLineSlice(br, maxMemory, 1)
		if len(kv) == 0 {
			return m, err
		}

		// Key ends at first colon.
		i := bytes.IndexByte(kv, ':')
		if i < 0 {
			return m, ProtocolError("malformed MIME header line: " + string(kv))
		}
		key, ok := canonicalMIMEHeaderKey(kv[:i]) // in place, as Go's (the errors below show it)
		if !ok {
			return m, ProtocolError("malformed MIME header line: " + string(kv))
		}
		for _, c := range kv[i+1:] {
			if !validHeaderValueByte(c) {
				return m, ProtocolError("malformed MIME header line: " + string(kv))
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
		return ProtocolError(fmt.Sprintf("malformed MIME header: missing colon: %q", line))
	}
	return nil
}

// CanonicalMIMEHeaderKey returns the canonical format of the
// MIME header key s. The canonicalization converts the first
// letter and any letter following a hyphen to upper case;
// the rest are converted to lowercase. For example, the
// canonical key for "accept-encoding" is "Accept-Encoding".
// MIME header keys are assumed to be ASCII only.
// If s contains a space or invalid header field bytes as
// defined by RFC 9112, it is returned without modifications.
func CanonicalMIMEHeaderKey(s string) string {
	// Quick check for canonical encoding.
	upper := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !validHeaderFieldByte(c) {
			return s
		}
		if upper && 'a' <= c && c <= 'z' {
			s, _ = canonicalMIMEHeaderKey([]byte(s))
			return s
		}
		if !upper && 'A' <= c && c <= 'Z' {
			s, _ = canonicalMIMEHeaderKey([]byte(s))
			return s
		}
		upper = c == '-'
	}
	return s
}

const toLower = 'a' - 'A'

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
