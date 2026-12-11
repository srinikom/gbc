// Adapted from Go's net/http (Copyright 2009 The Go Authors; BSD
// license): request parsing and forms, without the transport layer
// (docs/design/0050-networking.md decisions 6 and 7).

package http

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

// maxBodySize bounds a request or response body read into memory
// (0050 decision 6); a larger request gets 413.
const maxBodySize = 10 << 20

// maxHeaderBytes bounds the request line and header (Go's
// DefaultMaxHeaderBytes); a larger one gets 431.
const maxHeaderBytes = 1 << 20

// ErrBodyNotAllowed is returned by ResponseWriter.Write calls when the
// HTTP method or response code does not permit a body.
var ErrBodyNotAllowed = errors.New("http: request method or response status code does not allow body")

// ErrServerClosed is returned by Serve and ListenAndServe after the
// server's listener is closed by Server.Close.
var ErrServerClosed = errors.New("http: Server closed")

// ErrMissingFile, ErrNotSupported and the protocol errors of Go are
// not declared (no multipart forms).

// A Request represents an HTTP request received by a server or to be
// sent by a client. Its Body owns the bytes read from the connection
// (0050 decision 6): nothing in a Request borrows the connection.
type Request struct {
	Method        string
	URL           *url.URL
	Proto         string // "HTTP/1.0"
	ProtoMajor    int    // 1
	ProtoMinor    int    // 0
	Header        Header
	Body          io.ReadCloser
	ContentLength int64
	Close         bool
	Host          string
	Form          url.Values
	PostForm      url.Values
	RemoteAddr    string
	RequestURI    string

	// MultipartForm is the parsed multipart form, including file
	// uploads. This field is only available after ParseMultipartForm
	// is called.
	MultipartForm *multipart.Form

	// Trailer holds the trailer of a chunked request body, read with
	// the body (GBC reads bodies whole; Go fills it at the body's EOF).
	Trailer Header

	// Pattern is the ServeMux pattern that matched the request. It is
	// empty if the request was not matched against a pattern.
	Pattern string

	ctx     context.Context // nil: context.Background() (WithContext, Clone)
	mpState int             // mpNone, mpByReader or mpByParse (wire.go)

	// the matched pattern's wildcard names and their values (Go keeps
	// the pattern itself), and the values SetPathValue set for other
	// names
	pathNames   []string
	matches     []string
	otherValues map[string]string
}

// PathValue returns the value for the named path wildcard in the
// ServeMux pattern that matched the request. It returns the empty
// string if the request was not matched against a pattern or there is
// no such wildcard in the pattern.
func (r *Request) PathValue(name string) string {
	if i := r.patIndex(name); i >= 0 {
		return r.matches[i]
	}
	return r.otherValues[name]
}

// SetPathValue sets name to value, so that subsequent calls to
// r.PathValue(name) return value.
func (r *Request) SetPathValue(name, value string) {
	if i := r.patIndex(name); i >= 0 {
		r.matches[i] = value
	} else {
		if r.otherValues == nil {
			r.otherValues = map[string]string{}
		}
		r.otherValues[name] = value
	}
}

// patIndex returns the index of name in the matched pattern's
// wildcards, or -1.
func (r *Request) patIndex(name string) int {
	for i := range r.pathNames {
		if r.pathNames[i] == name {
			return i
		}
	}
	return -1
}

// body is a request or response body: the bytes, read once into
// memory, behind a mutex (io.Reader takes a shared receiver).
type body struct {
	mu sync.Mutex //gbc:guards s
	s  bodyState
}

type bodyState struct {
	data   []byte
	pos    int
	closed bool

	// The error after the bytes (a body cut short: Go's body returns
	// it when it is read; GBC reads it ahead), else io.EOF.
	errSet        bool
	errUnexpected bool // io.ErrUnexpectedEOF
	errMsg        string
}

func newBody(data []byte) *body {
	return &body{s: bodyState{data: data}}
}

// newBodyErr is a body whose reads return data and then err.
//
//gbc:param err=ref
func newBodyErr(data []byte, err error) *body {
	return &body{s: bodyState{data: data, errSet: true, errUnexpected: err == io.ErrUnexpectedEOF, errMsg: err.Error()}}
}

func (s *bodyState) endErr() error {
	if !s.errSet {
		return io.EOF
	}
	if s.errUnexpected {
		return io.ErrUnexpectedEOF
	}
	return errors.New(s.errMsg)
}

// Read reads from the body; after Close it fails as Go's does.
func (b *body) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.s.closed {
		return 0, errors.New("http: invalid Read on closed Body")
	}
	if b.s.pos >= len(b.s.data) {
		return 0, b.s.endErr()
	}
	n := copy(p, b.s.data[b.s.pos:])
	b.s.pos += n
	return n, nil
}

// Close marks the body closed.
func (b *body) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.s.closed = true
	return nil
}

// noBody is the body of a request without one (Go's NoBody).
type noBody struct{}

func (noBody) Read(p []byte) (int, error) { return 0, io.EOF }
func (noBody) Close() error               { return nil }

// NoBody is an io.ReadCloser with no bytes; Read always returns EOF.
var NoBody = noBody{}

// ProtoAtLeast reports whether the HTTP protocol used in the request
// is at least major.minor.
func (r *Request) ProtoAtLeast(major, minor int) bool {
	return r.ProtoMajor > major ||
		r.ProtoMajor == major && r.ProtoMinor >= minor
}

// Context returns the request's context: the one given to WithContext
// or Clone, else context.Background(). GBC's server never cancels it
// (it does not notice a client that went away, and has no timeouts).
func (r *Request) Context() context.Context {
	if r.ctx != nil {
		//gbc:clone
		ctx := r.ctx
		return ctx
	}
	return context.Background()
}

// UserAgent returns the client's User-Agent, if sent in the request.
func (r *Request) UserAgent() string {
	return r.Header.Get("User-Agent")
}

// Referer returns the referring URL, if sent in the request.
func (r *Request) Referer() string {
	return r.Header.Get("Referer")
}

// ParseForm populates r.Form and r.PostForm: the URL query, and for a
// POST, PUT or PATCH with an application/x-www-form-urlencoded body
// the body's values, which come first in Form. It reads the body.
func (r *Request) ParseForm() error {
	var err error
	if r.PostForm == nil {
		if r.Method == "POST" || r.Method == "PUT" || r.Method == "PATCH" {
			r.PostForm, err = r.parsePostForm()
		}
		if r.PostForm == nil {
			r.PostForm = make(url.Values)
		}
	}
	if r.Form == nil {
		if len(r.PostForm) > 0 {
			r.Form = make(url.Values)
			for k, vs := range r.PostForm {
				for _, v := range vs {
					r.Form.Add(k, v)
				}
			}
		}
		newValues, e := url.ParseQuery(r.URL.RawQuery)
		if err == nil {
			err = e
		}
		if newValues == nil {
			newValues = make(url.Values)
		}
		if r.Form == nil {
			r.Form = newValues
		} else {
			for k, vs := range newValues {
				for _, v := range vs {
					r.Form.Add(k, v)
				}
			}
		}
	}
	return err
}

func (r *Request) parsePostForm() (url.Values, error) {
	if r.Body == nil {
		return nil, errors.New("missing form body")
	}
	ct := r.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	ct = strings.ToLower(strings.TrimSpace(ct))
	if ct != "application/x-www-form-urlencoded" {
		return nil, nil
	}
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	return url.ParseQuery(string(b))
}

// FormValue returns the first value for the named component of the
// query or the form body, calling ParseForm if necessary; "" if absent.
func (r *Request) FormValue(key string) string {
	if r.Form == nil {
		r.ParseMultipartForm(defaultMaxMemory)
	}
	return r.Form.Get(key)
}

// PostFormValue returns the first value for the named component of
// the POST, PUT or PATCH body.
func (r *Request) PostFormValue(key string) string {
	if r.PostForm == nil {
		r.ParseMultipartForm(defaultMaxMemory)
	}
	return r.PostForm.Get(key)
}

// connReader buffers the bytes read from a connection.
type connReader struct {
	buf  []byte
	pos  int
	err  error // sticky read error
	read int   // bytes taken since the last reset (header limit)

	// exact: read no byte past what is asked for (ReadRequest and
	// ReadResponse leave the rest in their bufio.Reader, as Go's).
	exact bool
	need  int // exact: the bytes the caller asks for (1 for a line)

	bodyStarted bool // readBody began reading the body's bytes
}

// fill reads more bytes from c; false at end of input or on an error.
func (cr *connReader) fill(c func(n int) ([]byte, error)) bool {
	if cr.err != nil {
		return false
	}
	if cr.pos > 0 {
		n := len(cr.buf) - cr.pos
		for i := 0; i < n; i++ {
			cr.buf[i] = cr.buf[cr.pos+i]
		}
		cr.buf = cr.buf[:n]
		cr.pos = 0
	}
	size := 4096
	if cr.exact && cr.need < size {
		size = cr.need
		if size < 1 {
			size = 1
		}
	}
	data, err := c(size)
	n := len(data)
	cr.buf = append(cr.buf, data...)
	if err != nil {
		cr.err = err
	}
	return n > 0
}

var errHeaderTooLarge = errors.New("http: request header too large")
var errInvalidHeaderName = errors.New("invalid header name")
var errUnsupportedTE = errors.New("unsupported transfer encoding")
var errTooLarge = errors.New("http: request body too large")

// readLine returns the next line without its CRLF or LF.
func (cr *connReader) readLine(c func(n int) ([]byte, error)) (string, error) {
	for {
		if i := indexByteFrom(cr.buf, cr.pos, '\n'); i >= 0 {
			line := cr.buf[cr.pos:i]
			cr.read += i + 1 - cr.pos
			cr.pos = i + 1
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			if cr.read > maxHeaderBytes {
				return "", errHeaderTooLarge
			}
			return string(line), nil
		}
		if len(cr.buf)-cr.pos > maxHeaderBytes {
			return "", errHeaderTooLarge
		}
		cr.need = 1
		if !cr.fill(c) {
			if cr.err == nil || cr.err == io.EOF {
				if len(cr.buf) > cr.pos && cr.exact {
					// bufio.Reader.ReadLine returns a last line
					// without its newline (ReadRequest, ReadResponse)
					line := cr.buf[cr.pos:]
					cr.read += len(line)
					cr.pos = len(cr.buf)
					return string(line), nil
				}
				if len(cr.buf) > cr.pos {
					return "", io.ErrUnexpectedEOF
				}
				return "", io.EOF
			}
			//gbc:take
			return "", cr.err
		}
	}
}

func indexByteFrom(b []byte, from int, c byte) int {
	for i := from; i < len(b); i++ {
		if b[i] == c {
			return i
		}
	}
	return -1
}

// readFull reads exactly n bytes.
func (cr *connReader) readFull(c func(n int) ([]byte, error), n int) ([]byte, error) {
	for len(cr.buf)-cr.pos < n {
		cr.need = n - (len(cr.buf) - cr.pos)
		if !cr.fill(c) {
			part := make([]byte, len(cr.buf)-cr.pos)
			copy(part, cr.buf[cr.pos:])
			cr.pos = len(cr.buf)
			if cr.err == nil || cr.err == io.EOF {
				return part, io.ErrUnexpectedEOF
			}
			//gbc:take
			return part, cr.err
		}
	}
	out := make([]byte, n)
	copy(out, cr.buf[cr.pos:cr.pos+n])
	cr.pos += n
	return out, nil
}

// readToEOF reads the rest of the connection (a close-delimited body).
func (cr *connReader) readToEOF(c func(n int) ([]byte, error)) ([]byte, error) {
	cr.need = 4096
	for cr.fill(c) {
		if len(cr.buf)-cr.pos > maxBodySize {
			return nil, errTooLarge
		}
	}
	if cr.err != nil && cr.err != io.EOF {
		//gbc:take
		return nil, cr.err
	}
	out := make([]byte, len(cr.buf)-cr.pos)
	copy(out, cr.buf[cr.pos:])
	cr.pos = len(cr.buf)
	return out, nil
}

// readHeader reads header lines up to the blank line.
func (cr *connReader) readHeader(c func(n int) ([]byte, error)) (Header, error) {
	h := make(Header)
	for {
		line, err := cr.readLine(c)
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return nil, err
		}
		if line == "" {
			return h, nil
		}
		if line[0] == ' ' || line[0] == '\t' {
			return nil, errors.New("malformed MIME header initial line: " + line)
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return nil, errors.New("malformed MIME header line: " + line)
		}
		if k == "" || strings.IndexByte(k, ' ') >= 0 || strings.IndexByte(k, '\t') >= 0 {
			return nil, errInvalidHeaderName
		}
		for i := 0; i < len(k); i++ {
			if !validHeaderFieldByte(k[i]) {
				return nil, errInvalidHeaderName
			}
		}
		h.Add(k, strings.Trim(v, " \t"))
	}
}

// readBody reads a message body framed by the header: chunked, a
// Content-Length, or (closeDelim) the rest of the connection.
//
//gbc:param h=ref
func (cr *connReader) readBody(c func(n int) ([]byte, error), h Header, closeDelim bool) ([]byte, int64, Header, error) {
	if te := h.Get("Transfer-Encoding"); te != "" {
		if !strings.EqualFold(te, "chunked") {
			return nil, -1, nil, errUnsupportedTE
		}
		cr.bodyStarted = true
		b, trailer, err := cr.readChunked(c)
		return b, -1, trailer, err
	}
	if cl := h.Values("Content-Length"); len(cl) > 0 {
		for _, v := range cl[1:] {
			if v != cl[0] {
				return nil, 0, nil, errors.New("http: message cannot contain multiple Content-Length headers; got " + strconv.Quote(strings.Join(cl, ", ")))
			}
		}
		n, err := strconv.ParseUint(strings.TrimSpace(cl[0]), 10, 63)
		if err != nil {
			return nil, 0, nil, errors.New("bad Content-Length " + strconv.Quote(cl[0]))
		}
		if n > maxBodySize {
			return nil, int64(n), nil, errTooLarge
		}
		cr.bodyStarted = true
		b, err := cr.readFull(c, int(n))
		return b, int64(n), nil, err
	}
	if closeDelim {
		cr.bodyStarted = true
		b, err := cr.readToEOF(c)
		return b, -1, nil, err
	}
	return nil, 0, nil, nil
}

// readChunked reads a chunked body and its trailer (for the message's
// Trailer field, as Go's; nil when empty).
func (cr *connReader) readChunked(c func(n int) ([]byte, error)) ([]byte, Header, error) {
	var out []byte
	for {
		line, err := cr.readLine(c)
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return out, nil, err
		}
		if i := strings.IndexByte(line, ';'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		n, err := strconv.ParseUint(line, 16, 63)
		if err != nil || line == "" {
			return out, nil, errors.New("invalid byte in chunk length")
		}
		if n == 0 {
			break
		}
		if uint64(len(out))+n > maxBodySize {
			return nil, nil, errTooLarge
		}
		b, err := cr.readFull(c, int(n))
		out = append(out, b...)
		if err != nil {
			return out, nil, err
		}
		crlf, err := cr.readLine(c)
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return out, nil, err
		}
		if crlf != "" {
			return out, nil, errors.New("malformed chunked encoding")
		}
	}
	trailer, err := cr.readHeader(c)
	if err != nil {
		return nil, nil, err
	}
	if len(trailer) == 0 {
		return out, nil, nil
	}
	return out, trailer, nil
}

// ParseHTTPVersion parses an HTTP version string ("HTTP/1.0" returns
// 1, 0, true).
func ParseHTTPVersion(vers string) (major, minor int, ok bool) {
	switch vers {
	case "HTTP/1.1":
		return 1, 1, true
	case "HTTP/1.0":
		return 1, 0, true
	}
	if !strings.HasPrefix(vers, "HTTP/") {
		return 0, 0, false
	}
	if len(vers) != len("HTTP/X.Y") {
		return 0, 0, false
	}
	if vers[6] != '.' {
		return 0, 0, false
	}
	maj, err := strconv.ParseUint(vers[5:6], 10, 0)
	if err != nil {
		return 0, 0, false
	}
	min, err := strconv.ParseUint(vers[7:8], 10, 0)
	if err != nil {
		return 0, 0, false
	}
	return int(maj), int(min), true
}

// badRequestError is a request that gets a 4xx answer and closes the
// connection.
type badRequestError struct {
	code int
	what string
}

func (e *badRequestError) Error() string { return e.what }

// readRequest reads and parses one request from c: request line,
// header, and the whole body (0050 decision 6).
func readRequest(cr *connReader, c func(n int) ([]byte, error)) (*Request, error) {
	cr.read = 0
	line, err := cr.readLine(c)
	if err != nil {
		if err == errHeaderTooLarge {
			return nil, &badRequestError{431, ""}
		}
		return nil, err
	}
	method, rest, ok1 := strings.Cut(line, " ")
	requestURI, proto, ok2 := strings.Cut(rest, " ")
	if !ok1 || !ok2 {
		return nil, &badRequestError{400, ""} // Go: "malformed HTTP request", not sent
	}
	if method == "" || !validMethod(method) {
		return nil, &badRequestError{400, ""}
	}
	major, minor, ok := ParseHTTPVersion(proto)
	if !ok || major != 1 {
		if ok {
			return nil, &badRequestError{505, "unsupported protocol version"}
		}
		return nil, &badRequestError{400, ""}
	}
	u, err := url.ParseRequestURI(requestURI)
	if err != nil {
		return nil, &badRequestError{400, ""}
	}
	req := &Request{Method: method, URL: u, RequestURI: requestURI, Proto: proto, ProtoMajor: major, ProtoMinor: minor}
	req.Header, err = cr.readHeader(c)
	if err != nil {
		if err == errHeaderTooLarge {
			return nil, &badRequestError{431, ""}
		}
		if err == io.ErrUnexpectedEOF {
			return nil, err
		}
		if err == errInvalidHeaderName {
			return nil, &badRequestError{400, "invalid header name"}
		}
		return nil, &badRequestError{400, ""}
	}
	hosts := req.Header.Values("Host")
	if req.ProtoAtLeast(1, 1) && len(hosts) == 0 {
		return nil, &badRequestError{400, "missing required Host header"}
	}
	if len(hosts) > 1 {
		return nil, &badRequestError{400, "too many Host headers"}
	}
	req.Host = req.URL.Host + ""
	if req.Host == "" && len(hosts) > 0 {
		req.Host = hosts[0]
	}
	req.Header.Del("Host")
	req.Close = shouldClose(req.ProtoMajor, req.ProtoMinor, req.Header)
	b, n, trailer, err := cr.readBody(c, req.Header, false)
	req.Trailer = trailer
	if err != nil {
		if err == errTooLarge {
			return nil, &badRequestError{413, ""}
		}
		if err == errUnsupportedTE {
			return nil, &badRequestError{501, ""}
		}
		if err == io.ErrUnexpectedEOF {
			return nil, err
		}
		return nil, &badRequestError{400, ""}
	}
	req.ContentLength = n
	if n == -1 {
		req.ContentLength = -1
		req.Header.Del("Transfer-Encoding")
	}
	if len(b) == 0 && n <= 0 && n != -1 {
		req.Body = NoBody
	} else {
		req.Body = newBody(b)
	}
	return req, nil
}

// shouldClose reports whether the connection closes after this
// message (Connection: close, or HTTP/1.0 without keep-alive).
func shouldClose(major, minor int, h Header) bool {
	conn := strings.ToLower(h.Get("Connection"))
	if major < 1 || major == 1 && minor == 0 {
		return !strings.Contains(conn, "keep-alive")
	}
	return strings.Contains(conn, "close")
}

func validMethod(m string) bool {
	for i := 0; i < len(m); i++ {
		if !validHeaderFieldByte(m[i]) {
			return false
		}
	}
	return true
}
