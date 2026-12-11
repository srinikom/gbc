// Adapted from Go's net/http (Copyright 2009 The Go Authors; BSD
// license): ReadRequest, ReadResponse, Request.Write, Response.Write,
// WithContext, Clone, ParseMultipartForm, FormFile and MaxBytesReader
// (M75 T6, docs/design/0069-net-extras.md decision 5). Bodies are read
// into memory as the server's and the client's are (0050 decision 6).

package http

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

// ProtocolError represents an HTTP protocol error.
type ProtocolError struct {
	ErrorString string
}

func (pe *ProtocolError) Error() string { return pe.ErrorString }

// GBC: ErrNotMultipart and ErrMissingBoundary are errors.New sentinels
// (Go declares them *ProtocolError; a package-level box cannot be
// returned without moving it, a sentinel keeps its identity).
var (
	// ErrNotMultipart is returned by Request.MultipartReader when the
	// request's Content-Type is not multipart/form-data.
	ErrNotMultipart = errors.New("request Content-Type isn't multipart/form-data")

	// ErrMissingBoundary is returned by Request.MultipartReader when the
	// request's Content-Type does not include a "boundary" parameter.
	ErrMissingBoundary = errors.New("no multipart boundary param in Content-Type")

	// ErrMissingFile is returned by FormFile when the provided file field name
	// is either not present in the request or not a file field.
	ErrMissingFile = errors.New("http: no such file")
)

// The multipart state of a Request (Go compares MultipartForm with a
// sentinel pointer).
const (
	mpNone     = 0
	mpByReader = 1 // MultipartReader was called
	mpByParse  = 2 // ParseMultipartForm read the body
)

const defaultMaxMemory = 32 << 20 // 32 MB

// ReadRequest reads and parses an incoming request from b. The body is
// read into memory (GBC; Go's Body reads from b); bytes after the
// request stay in b.
func ReadRequest(b *bufio.Reader) (*Request, error) {
	cr := connReader{exact: true}
	req, err := readRequestFrom(&cr, func(n int) ([]byte, error) {
		p := make([]byte, n)
		k, err := b.Read(p)
		p = p[:k]
		return p, err
	})
	if err == io.EOF && cr.read > 0 {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		return nil, err
	}
	req.Header.Del("Host")
	return req, nil
}

func badStringError(what, val string) error {
	return errors.New(what + " " + strconv.Quote(val))
}

// readRequestFrom is Go's readRequest over connReader.
func readRequestFrom(cr *connReader, c func(n int) ([]byte, error)) (*Request, error) {
	line, err := cr.readLine(c)
	if err != nil {
		return nil, err
	}
	method, rest, ok1 := strings.Cut(line, " ")
	requestURI, proto, ok2 := strings.Cut(rest, " ")
	if !ok1 || !ok2 {
		return nil, badStringError("malformed HTTP request", line)
	}
	if !validMethod(method) {
		return nil, badStringError("invalid method", method)
	}
	major, minor, ok := ParseHTTPVersion(proto)
	if !ok {
		return nil, badStringError("malformed HTTP version", proto)
	}
	rawurl := requestURI
	justAuthority := method == "CONNECT" && !strings.HasPrefix(rawurl, "/")
	if justAuthority {
		rawurl = "http://" + rawurl
	}
	u, err := url.ParseRequestURI(rawurl)
	if err != nil {
		return nil, err
	}
	if justAuthority {
		u.Scheme = ""
	}
	req := &Request{Method: method, URL: u, RequestURI: requestURI, Proto: proto, ProtoMajor: major, ProtoMinor: minor}
	h, err := cr.readHeader(c)
	if err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	req.Header = h
	if len(req.Header["Host"]) > 1 {
		return nil, errors.New("too many Host headers")
	}
	req.Host = req.URL.Host + ""
	if req.Host == "" {
		req.Host = req.Header.Get("Host")
	}
	if pragma := req.Header["Pragma"]; len(pragma) > 0 && pragma[0] == "no-cache" {
		if _, presentcc := req.Header["Cache-Control"]; !presentcc {
			req.Header["Cache-Control"] = []string{"no-cache"}
		}
	}
	req.Close = shouldClose(req.ProtoMajor, req.ProtoMinor, req.Header)
	if te := req.Header.Get("Transfer-Encoding"); te != "" && !strings.EqualFold(te, "chunked") {
		return nil, errors.New("unsupported transfer encoding: " + strconv.Quote(te))
	}
	body, n, trailer, err := cr.readBody(c, req.Header, false)
	if err != nil && (!cr.bodyStarted || err == errTooLarge) {
		return nil, err
	}
	req.Trailer = trailer

	req.ContentLength = n
	if n == -1 {
		req.Header.Del("Transfer-Encoding")
	}
	if err != nil {
		req.Body = newBodyErr(body, err) // Go reports it when the body is read
	} else if n == 0 {
		req.Body = NoBody
	} else {
		req.Body = newBody(body)
	}
	return req, nil
}

// ReadResponse reads and returns an HTTP response from r. The req
// parameter optionally specifies the Request that corresponds to this
// Response (its method; GBC: req must not be nil, and Response has no
// Request field). The body is read into memory; bytes after the
// response stay in r.
//
//gbc:param req=ref
func ReadResponse(r *bufio.Reader, req *Request) (*Response, error) {
	method := req.Method + ""
	cr := connReader{exact: true}
	return readResponse(&cr, func(n int) ([]byte, error) {
		p := make([]byte, n)
		k, err := r.Read(p)
		p = p[:k]
		return p, err
	}, method)
}

// Write writes an HTTP/1.1 request, which is the header and body, in
// wire format: the request line, Host, User-Agent, Connection: close
// when Close is set, Content-Length, the header sorted and the body.
// The body is read and closed.
func (r *Request) Write(w io.Writer) error {
	if r.URL == nil {
		return errors.New("http: Request.Write on Request with no Host or URL set")
	}
	_, err := w.Write(r.wireBytes(false, nil))
	if r.Body != nil {
		r.Body.Close()
	}
	return err
}

// WriteProxy is like [Request.Write] but writes the request in the form
// expected by an HTTP proxy. In particular, WriteProxy writes the
// initial Request-URI line of the request with an absolute URI, per
// section 5.3 of RFC 7230, including the scheme and host.
func (r *Request) WriteProxy(w io.Writer) error {
	if r.URL == nil {
		return errors.New("http: Request.Write on Request with no Host or URL set")
	}
	_, err := w.Write(r.wireBytes(true, nil))
	if r.Body != nil {
		r.Body.Close()
	}
	return err
}

// Write writes r to w in the HTTP/1.x server response format,
// including the status line, headers, body, and optional trailer.
// The body is read and closed.
func (r *Response) Write(w io.Writer) error {
	text := r.Status
	if text == "" {
		text = StatusText(r.StatusCode)
		if text == "" {
			text = "status code " + strconv.Itoa(r.StatusCode)
		}
	} else {
		text = strings.TrimPrefix(text, strconv.Itoa(r.StatusCode)+" ")
	}
	b := []byte(fmt.Sprintf("HTTP/%d.%d %03d %s\r\n", r.ProtoMajor, r.ProtoMinor, r.StatusCode, text))
	var body []byte
	if r.Body != nil {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			return err
		}
		body = data
		r.Body.Close()
	}
	contentLength := r.ContentLength
	closing := r.Close
	if contentLength == 0 && len(body) > 0 {
		contentLength = -1 // Go probes the body: its length is unknown
	}
	if contentLength == -1 && !closing && r.ProtoAtLeast(1, 1) && !r.Uncompressed {
		closing = true
	}
	if closing && !strings.Contains(strings.ToLower(r.Header.Get("Connection")), "close") {
		b = append(b, "Connection: close\r\n"...)
	}
	if contentLength > 0 || contentLength == 0 && bodyAllowedForStatus(r.StatusCode) {
		b = append(b, "Content-Length: "...)
		b = append(b, strconv.FormatInt(contentLength, 10)...)
		b = append(b, "\r\n"...)
	}
	b = appendHeader(b, r.Header, []string{"Content-Length", "Transfer-Encoding", "Trailer"})
	b = append(b, "\r\n"...)
	n := int64(len(body))
	if contentLength >= 0 && n > contentLength {
		b = append(b, body[:contentLength]...)
	} else {
		b = append(b, body...)
	}
	if _, err := w.Write(b); err != nil {
		return err
	}
	if contentLength >= 0 && n != contentLength {
		return fmt.Errorf("http: ContentLength=%d with Body length %d", contentLength, n)
	}
	return nil
}

// WithContext returns a copy of r with its context changed to ctx. The
// provided ctx must be non-nil. GBC: the copy's header, URL and forms
// are copies (Go shares them), and the body moves to the copy (Go
// shares the reader): r's body is empty afterwards.
func (r *Request) WithContext(ctx context.Context) *Request {
	if ctx == nil {
		panic("nil context")
	}
	return r.copyWith(ctx)
}

// Clone returns a deep copy of r with its context changed to ctx. The
// provided ctx must be non-nil. As in Go the body is not copied: it
// moves to the clone (Go shares the reader), and r's body is empty
// afterwards.
func (r *Request) Clone(ctx context.Context) *Request {
	if ctx == nil {
		panic("nil context")
	}
	return r.copyWith(ctx)
}

func (r *Request) copyWith(ctx context.Context) *Request {
	r2 := &Request{
		Method:        r.Method + "",
		Proto:         r.Proto + "",
		ProtoMajor:    r.ProtoMajor,
		ProtoMinor:    r.ProtoMinor,
		Header:        r.Header.Clone(),
		ContentLength: r.ContentLength,
		Close:         r.Close,
		Host:          r.Host + "",
		RemoteAddr:    r.RemoteAddr + "",
		RequestURI:    r.RequestURI + "",
		ctx:           ctx,
	}
	if r2.Header == nil && r.Header != nil {
		r2.Header = make(Header) // GBC's Clone returns nil for an empty header
	}
	if r.URL != nil {
		r2.URL = cloneURL(r.URL)
	}
	if r.Form != nil {
		r2.Form = cloneValues(r.Form)
	}
	if r.PostForm != nil {
		r2.PostForm = cloneValues(r.PostForm)
	}
	r2.Pattern = r.Pattern + ""
	r2.pathNames = append([]string(nil), r.pathNames...)
	r2.matches = append([]string(nil), r.matches...)
	if r.otherValues != nil {
		r2.otherValues = map[string]string{}
		for k, v := range r.otherValues {
			r2.otherValues[k] = v
		}
	}
	if r.Body != nil {
		//gbc:take
		b := r.Body
		r2.Body = b
		r.Body = NoBody
	}
	return r2
}

func cloneURL(u *url.URL) *url.URL {
	u2 := &url.URL{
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
		p, ok := u.User.Password()
		if ok {
			u2.User = url.UserPassword(u.User.Username(), p)
		} else {
			u2.User = url.User(u.User.Username())
		}
	}
	return u2
}

func cloneValues(v url.Values) url.Values {
	v2 := make(url.Values, len(v))
	for k, vv := range v {
		//gbc:clone
		v2[k] = vv
	}
	return v2
}

// ParseMultipartForm parses a request body as multipart/form-data.
// The whole request body is parsed and up to a total of maxMemory
// bytes of its file parts are stored in memory, with the remainder
// stored in memory too (GBC; Go uses temporary files).
// ParseMultipartForm calls [Request.ParseForm] if necessary.
func (r *Request) ParseMultipartForm(maxMemory int64) error {
	if r.mpState == mpByReader {
		return errors.New("http: multipart handled by MultipartReader")
	}
	var parseFormErr error
	if r.Form == nil {
		parseFormErr = r.ParseForm()
	}
	if r.MultipartForm != nil {
		return nil
	}
	boundary, err := r.multipartBoundary(false)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	src := strings.NewReader(string(data))
	mr := multipart.NewReader(src, boundary)
	f, err := mr.ReadForm(maxMemory)
	if err != nil {
		return err
	}
	if r.PostForm == nil {
		r.PostForm = make(url.Values)
	}
	if r.Form == nil {
		r.Form = make(url.Values)
	}
	keys := make([]string, 0, len(f.Value))
	for k := range f.Value {
		keys = append(keys, k)
	}
	for _, k := range keys {
		for i := range f.Value[k] {
			r.Form.Add(k, f.Value[k][i])
			r.PostForm.Add(k, f.Value[k][i])
		}
	}
	r.MultipartForm = f
	r.mpState = mpByParse
	return parseFormErr
}

// FormFile returns the first file for the provided form key.
// FormFile calls [Request.ParseMultipartForm] and [Request.ParseForm]
// if necessary. GBC: the *FileHeader is a copy of the form's.
func (r *Request) FormFile(key string) (multipart.File, *multipart.FileHeader, error) {
	if r.mpState == mpByReader {
		return nil, nil, errors.New("http: multipart handled by MultipartReader")
	}
	if r.MultipartForm == nil {
		err := r.ParseMultipartForm(defaultMaxMemory)
		if err != nil {
			return nil, nil, err
		}
	}
	if r.MultipartForm != nil && r.MultipartForm.File != nil {
		if fhs := r.MultipartForm.File[key]; len(fhs) > 0 {
			//gbc:clone
			fh := fhs[0]
			f, err := fh.Open()
			return f, fh, err
		}
	}
	return nil, nil, ErrMissingFile
}

// MaxBytesError is returned by [MaxBytesReader] when its read limit is exceeded.
type MaxBytesError struct {
	Limit int64
}

func (e *MaxBytesError) Error() string {
	// Due to Hyrum's law, this text cannot be changed.
	return "http: request body too large"
}

// newMaxBytesReader is MaxBytesReader (request_gbc.go) without w.
func newMaxBytesReader(r io.ReadCloser, n int64) io.ReadCloser {
	if n < 0 { // Treat negative limits as equivalent to 0.
		n = 0
	}
	return &maxBytesReader{r: r, s: maxBytesState{i: n, n: n}}
}

type maxBytesReader struct {
	r  io.ReadCloser // underlying reader
	mu sync.Mutex    //gbc:guards s
	s  maxBytesState
}

type maxBytesState struct {
	i      int64 // max bytes initially, for MaxBytesError
	n      int64 // max bytes remaining
	errSet bool  // a sticky error was returned
	tooBig bool  // the sticky error is a *MaxBytesError
	eof    bool  // the sticky error is io.EOF
	msg    string
}

func (l *maxBytesReader) Read(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.s.errSet {
		return 0, l.s.stickyErr()
	}
	if len(p) == 0 {
		return 0, nil
	}
	// If they asked for a 32KB byte read but only 5 bytes are
	// remaining, no need to read 32KB. 6 bytes will answer the
	// question of the whether we hit the limit or go past it.
	// 0 < len(p) < 2^63
	if int64(len(p))-1 > l.s.n {
		p = p[:l.s.n+1]
	}
	n, err := l.r.Read(p)

	// Normal path: we haven't exceeded the limit.
	if int64(n) <= l.s.n {
		l.s.n -= int64(n)
		if err != nil {
			l.s.errSet = true
			l.s.eof = err == io.EOF
			l.s.msg = err.Error()
		}
		return n, err
	}

	// The limit was exceeded.
	n = int(l.s.n)
	l.s.n = 0
	l.s.errSet = true
	l.s.tooBig = true
	return n, &MaxBytesError{l.s.i}
}

// stickyErr returns the error the reader returned last (GBC: the same
// error value is not kept; io.EOF stays io.EOF).
func (s *maxBytesState) stickyErr() error {
	if s.tooBig {
		return &MaxBytesError{s.i}
	}
	if s.eof {
		return io.EOF
	}
	return errors.New(s.msg)
}

func (l *maxBytesReader) Close() error {
	return l.r.Close()
}

// ProtoAtLeast reports whether the HTTP protocol used
// in the response is at least major.minor.
func (r *Response) ProtoAtLeast(major, minor int) bool {
	return r.ProtoMajor > major ||
		r.ProtoMajor == major && r.ProtoMinor >= minor
}

// multipartBoundary checks the request's Content-Type and returns its
// boundary (Go's multipartReader without the reader).
func (r *Request) multipartBoundary(allowMixed bool) (string, error) {
	v := r.Header.Get("Content-Type")
	if v == "" {
		return "", ErrNotMultipart
	}
	if r.Body == nil {
		return "", errors.New("missing form body")
	}
	d, params, err := mime.ParseMediaType(v)
	if err != nil || !(d == "multipart/form-data" || allowMixed && d == "multipart/mixed") {
		return "", ErrNotMultipart
	}
	boundary, ok := params["boundary"]
	if !ok {
		return "", ErrMissingBoundary
	}
	return boundary, nil
}

// TrailerPrefix is a magic prefix for [ResponseWriter.Header] map keys
// that, if present, signals that the map entry is actually for
// the response trailers, and not the response headers.
const TrailerPrefix = "Trailer:"
