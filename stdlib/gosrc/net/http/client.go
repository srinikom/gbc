// Adapted from Go's net/http (Copyright 2009 The Go Authors; BSD
// license): a client that opens one connection per request and reads
// the whole response (docs/design/0050-networking.md decision 11).

package http

import (
	"errors"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// A Response represents the response from an HTTP request. Its Body
// owns the bytes read from the connection, which is closed before the
// client returns.
type Response struct {
	Status        string // e.g. "200 OK"
	StatusCode    int    // e.g. 200
	Proto         string // e.g. "HTTP/1.0"
	ProtoMajor    int    // e.g. 1
	ProtoMinor    int    // e.g. 0
	Header        Header
	Body          io.ReadCloser
	ContentLength int64
	Close         bool
	Uncompressed  bool

	// Trailer holds the trailer of a chunked body, read with the body
	// (GBC reads bodies whole; Go fills it at the body's EOF).
	Trailer Header

	// reqURL is a copy of the URL of the request that was sent for
	// this response (Go's Request.URL), for Location; nil for a
	// response read with ReadResponse.
	reqURL *url.URL
}

// A Client is an HTTP client. GBC's opens one connection per request
// and follows no redirects; Timeout is not enforced (no deadlines,
// docs/limitations.md).
type Client struct {
	// Transport specifies the mechanism by which individual
	// HTTP requests are made.
	// If nil, DefaultTransport is used.
	Transport RoundTripper

	// Jar specifies the cookie jar.
	//
	// The Jar is used to insert relevant cookies into every
	// outbound Request and is updated with the cookie values
	// of every inbound Response.
	//
	// If Jar is nil, cookies are only sent if they are explicitly
	// set on the Request.
	Jar CookieJar

	Timeout time.Duration
}

// DefaultClient is the default Client and is used by Get, Head, and
// Post.
var DefaultClient = &Client{}

// NewRequest returns a new client Request for the method, URL and
// optional body, which is read into memory now.
func NewRequest(method, rawURL string, body io.Reader) (*Request, error) {
	if method == "" {
		method = "GET"
	}
	if !validMethod(method) {
		return nil, errors.New("net/http: invalid method " + strconv.Quote(method))
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	host := u.Host + ""
	req := &Request{Method: method, URL: u, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Header: make(Header), Host: host, Body: NoBody}
	if body != nil {
		b, err := io.ReadAll(body)
		if err != nil {
			return nil, err
		}
		req.ContentLength = int64(len(b))
		req.Body = newBody(b)
	}
	return req, nil
}

// Get issues a GET to the specified URL with DefaultClient.
func Get(url string) (*Response, error) {
	return DefaultClient.Get(url)
}

// Head issues a HEAD to the specified URL with DefaultClient.
func Head(url string) (*Response, error) {
	return DefaultClient.Head(url)
}

// Post issues a POST to the specified URL with DefaultClient.
func Post(url, contentType string, body io.Reader) (*Response, error) {
	return DefaultClient.Post(url, contentType, body)
}

// Get issues a GET to the specified URL.
func (c *Client) Get(url string) (*Response, error) {
	req, err := NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	return c.Do(req)
}

// Head issues a HEAD to the specified URL.
func (c *Client) Head(url string) (*Response, error) {
	req, err := NewRequest("HEAD", url, nil)
	if err != nil {
		return nil, err
	}
	return c.Do(req)
}

// Post issues a POST to the specified URL with the body and its
// Content-Type.
func (c *Client) Post(url, contentType string, body io.Reader) (*Response, error) {
	req, err := NewRequest("POST", url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	return c.Do(req)
}

// Do sends an HTTP request and returns an HTTP response. Errors are
// *url.Error values, as in Go.
func (c *Client) Do(req *Request) (*Response, error) {
	if c.Jar != nil {
		cookies := c.Jar.Cookies(req.URL)
		for i := range cookies {
			req.AddCookie(cookies[i])
		}
	}
	var resp *Response
	var err error
	if c.Transport != nil {
		resp, err = c.Transport.RoundTrip(req)
	} else {
		resp, err = defaultRoundTrip(req)
	}
	if err == nil && c.Jar != nil {
		if rc := resp.Cookies(); len(rc) > 0 {
			c.Jar.SetCookies(req.URL, rc)
		}
	}
	if err != nil {
		op := req.Method[:1] + strings.ToLower(req.Method[1:])
		return nil, &url.Error{Op: op, URL: req.URL.String(), Err: err}
	}
	return resp, nil
}

// send writes req on a new connection and reads the response. With a
// proxy (an http:// URL), the connection is to the proxy and the
// request line carries the absolute URL (Go's transport for an http
// request through an HTTP proxy).
//
//gbc:param proxy=own
func (req *Request) send(proxy *url.URL) (*Response, error) {
	if req.URL.Scheme != "http" {
		if req.URL.Scheme == "" {
			return nil, errors.New("unsupported protocol scheme \"\"")
		}
		return nil, errors.New("unsupported protocol scheme " + strconv.Quote(req.URL.Scheme))
	}
	if req.URL.Host == "" {
		return nil, errors.New("http: no Host in request URL")
	}
	addr := req.URL.Host + ""
	if req.URL.Port() == "" {
		addr = strings.TrimSuffix(addr, ":") + ":80"
	}
	var extra Header
	if proxy != nil {
		if proxy.Scheme != "http" {
			return nil, errors.New("proxyconnect tcp: GBC supports only http:// proxies, not " + strconv.Quote(proxy.Scheme))
		}
		addr = canonicalAddr(proxy)
		if proxy.User != nil {
			extra = make(Header)
			p, _ := proxy.User.Password()
			extra.Set("Proxy-Authorization", "Basic "+basicAuth(proxy.User.Username(), p))
		}
	}
	// httptrace hooks of the request's context (M75 T10, trace_gbc.go)
	traceGetConn(req, addr)
	traceConnectStart(req, "tcp", addr)
	conn, err := net.Dial("tcp", addr)
	traceConnectDone(req, "tcp", addr, err)
	if err != nil {
		if proxy != nil {
			return nil, errors.New("proxyconnect tcp: " + err.Error())
		}
		return nil, err
	}
	defer conn.Close()
	traceGotConn(req, conn)
	_, werr := conn.Write(req.wireBytes(proxy != nil, extra))
	traceWroteHeaders(req)
	traceWroteRequest(req, werr)
	if werr != nil {
		return nil, werr
	}
	var cr connReader
	first := true
	resp, err := readResponse(&cr, func(n int) ([]byte, error) {
		p := make([]byte, n)
		k, err := conn.Read(p)
		p = p[:k]
		if first && k > 0 {
			first = false
			traceGotFirstResponseByte(req)
		}
		return p, err
	}, req.Method)
	if err != nil {
		return nil, err
	}
	resp.reqURL = cloneURL(req.URL)
	return resp, nil
}

// canonicalAddr returns u's host:port, the port defaulting to the
// scheme's (Go's canonicalAddr, without IDNA conversion).
func canonicalAddr(u *url.URL) string {
	port := u.Port()
	if port == "" {
		switch u.Scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		case "socks5", "socks5h":
			port = "1080"
		}
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// wireBytes formats req as Go's transport does: request line, Host,
// User-Agent, Content-Length, the header sorted, then extra (Go's
// extra headers: Proxy-Authorization); Accept-Encoding is not sent (no
// compression). usingProxy writes the absolute URL in the request line
// (Go's Request.write for a proxy).
//
//gbc:param extra=own
func (req *Request) wireBytes(usingProxy bool, extra Header) []byte {
	uri := req.URL.RequestURI()
	host := req.Host
	if host == "" {
		host = req.URL.Host
	}
	if usingProxy && req.URL.Scheme != "" && req.URL.Opaque == "" {
		uri = req.URL.Scheme + "://" + host + uri
	}
	method := req.Method
	if method == "" {
		method = "GET"
	}
	b := []byte(method + " " + uri + " HTTP/1.1\r\nHost: " + host + "\r\n")
	userAgent := "Go-http-client/1.1"
	if req.Header.has("User-Agent") {
		userAgent = req.Header.Get("User-Agent")
	}
	if userAgent != "" {
		userAgent = strings.ReplaceAll(userAgent, "\n", " ")
		b = append(b, "User-Agent: "...)
		b = append(b, userAgent...)
		b = append(b, "\r\n"...)
	}
	if req.Close && !strings.Contains(strings.ToLower(req.Header.Get("Connection")), "close") {
		b = append(b, "Connection: close\r\n"...)
	}
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
	}
	if len(body) > 0 || req.Method == "POST" || req.Method == "PUT" || req.Method == "PATCH" {
		b = append(b, "Content-Length: "...)
		b = append(b, strconv.Itoa(len(body))...)
		b = append(b, "\r\n"...)
	}
	b = appendHeader(b, req.Header, []string{"Host", "User-Agent", "Content-Length", "Transfer-Encoding", "Trailer"})
	if extra != nil {
		b = appendHeader(b, extra, nil)
	}
	b = append(b, "\r\n"...)
	b = append(b, body...)
	return b
}

// readResponse reads a response: status line, header and the whole
// body (Content-Length, chunked, or up to the end of the connection).
func readResponse(cr *connReader, c func(n int) ([]byte, error), method string) (*Response, error) {
	line, err := cr.readLine(c)
	if err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	proto, status, ok := strings.Cut(line, " ")
	if !ok {
		return nil, errors.New("malformed HTTP response " + strconv.Quote(line))
	}
	status = strings.TrimLeft(status, " ")
	statusCode, _, _ := strings.Cut(status, " ")
	if len(statusCode) != 3 {
		return nil, errors.New("malformed HTTP status code " + strconv.Quote(statusCode))
	}
	code, err := strconv.Atoi(statusCode)
	if err != nil || code < 0 {
		return nil, errors.New("malformed HTTP status code " + strconv.Quote(statusCode))
	}
	major, minor, ok := ParseHTTPVersion(proto)
	if !ok {
		return nil, errors.New("malformed HTTP version " + strconv.Quote(proto))
	}
	h, err := cr.readHeader(c)
	if err != nil {
		return nil, err
	}
	resp := &Response{Status: status, StatusCode: code, Proto: proto, ProtoMajor: major, ProtoMinor: minor, Header: h}
	resp.Close = shouldClose(major, minor, resp.Header)
	if method == "HEAD" || !bodyAllowedForStatus(code) {
		resp.ContentLength = -1
		if cl := resp.Header.Get("Content-Length"); cl != "" && method == "HEAD" {
			if n, err := strconv.ParseInt(cl, 10, 64); err == nil {
				resp.ContentLength = n
			}
		}
		if !bodyAllowedForStatus(code) {
			resp.ContentLength = 0
		}
		resp.Body = NoBody
		return resp, nil
	}
	chunked := resp.Header.Get("Transfer-Encoding") != ""
	b, n, trailer, err := cr.readBody(c, resp.Header, true)
	if err != nil && (!cr.bodyStarted || err == errTooLarge) {
		return nil, err
	}
	resp.Trailer = trailer

	resp.ContentLength = n
	if n == -1 {
		resp.Header.Del("Transfer-Encoding")
		if !chunked {
			resp.Close = true // an unbounded body (Go's readTransfer)
		}
	}
	if err != nil {
		resp.Body = newBodyErr(b, err) // Go reports it when the body is read
	} else {
		resp.Body = newBody(b)
	}
	return resp, nil
}
