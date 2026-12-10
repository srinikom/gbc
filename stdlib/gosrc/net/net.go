// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package net: GBC standard library (docs/design/0050-networking.md).
//
// TCP over IPv4 and IPv6 with blocking sockets: a call that waits
// (Accept, Dial, Read, Write) hands the processor over, so other
// goroutines keep running. A *TCPConn or *TCPListener owns its
// descriptor and closes it when destroyed; Close, like Read and Write,
// takes a shared receiver: it shuts the socket down (waking a goroutine
// blocked on it) and the descriptor is released by the destructor, so a
// connection may be read by one goroutine and closed by another. Hosts
// are numeric addresses, "localhost" or empty (no DNS resolver).
//
// Address values (M99 T1, docs/design/0078-os-net-http-slog-coverage.md
// decision 1): ipnet.go, mac.go and addrs.go are Go 1.26.2's ip.go,
// parse.go, mac.go, udpsock.go, unixsock.go, iprawsock.go and ipsock.go
// pieces with these edits: an IP, IPMask or HardwareAddr owns its bytes,
// so where Go returns a sub-slice of an argument (To4, the network
// number and mask in IPNet.String and Contains) GBC copies the bytes or
// indexes into the argument; the predicates index ip through is4/v4
// instead of calling To4 on a parameter (a view has no methods);
// DefaultMask returns a new mask instead of a shared global; ParseMAC
// returns its error at each failure instead of through goto;
// AppendText appends String's text (Go's netip.AppendTo produces the
// same); Resolve{TCP,UDP,IP}Addr resolve numeric hosts and "localhost"
// only, a protocol in "ip:proto" must be a number, and a port is a
// number or http/https (no /etc/services).
//
// Written in Go and lowered by go run ./stdlib/lower; the externs are
// in extern_gbc.go.
package net

import (
	"errors"
	"io"
	"sync/atomic"
)

// Addr is a network end point address.
type Addr interface {
	Network() string // name of the network ("tcp")
	String() string  // string form of the address ("192.0.2.1:25")
}

// Conn is a generic stream-oriented network connection. Read, Write
// and Close may be called by several goroutines at once.
type Conn interface {
	// Read reads data from the connection; at the end of the stream it
	// returns 0, io.EOF.
	//gbc:param b=mutview
	Read(b []byte) (n int, err error)
	// Write writes all of b to the connection.
	//gbc:param b=view
	Write(b []byte) (n int, err error)
	// Close shuts the connection down; blocked Read and Write calls
	// return errors. The descriptor is released when the connection is
	// destroyed.
	Close() error
	// LocalAddr returns the local network address.
	LocalAddr() Addr
	// RemoteAddr returns the remote network address.
	RemoteAddr() Addr
}

// A Listener is a generic network listener for stream-oriented
// protocols. Accept and Close may be called by several goroutines at
// once: Close makes a blocked Accept return an error.
type Listener interface {
	// Accept waits for and returns the next connection.
	Accept() (Conn, error)
	// Close closes the listener.
	Close() error
	// Addr returns the listener's network address.
	Addr() Addr
}

// An Error represents a network error.
type Error interface {
	error
	Timeout() bool   // Is the error a timeout?
	Temporary() bool // Deprecated in Go; always false here.
}

// ErrClosed is the error returned by an I/O call on a network
// connection that has already been closed.
var ErrClosed = errors.New("use of closed network connection")

// OpError is the error type usually returned by functions in the net
// package. It describes the operation, network type, and address of an
// error.
type OpError struct {
	// Op is the operation which caused the error, such as "read" or
	// "write".
	Op string
	// Net is the network type on which this error occurred, such as
	// "tcp" or "udp6".
	Net string
	// Source is the corresponding local network address.
	Source Addr
	// Addr is the network address for which this error occurred.
	Addr Addr
	// Err is the error that occurred during the operation.
	Err error
}

func (e *OpError) Unwrap() error { return e.Err }

func (e *OpError) Error() string {
	s := e.Op
	if e.Net != "" {
		s += " " + e.Net
	}
	if e.Source != nil {
		s += " " + e.Source.String()
	}
	if e.Addr != nil {
		if e.Source != nil {
			s += "->"
		} else {
			s += " "
		}
		s += e.Addr.String()
	}
	s += ": " + e.Err.Error()
	return s
}

// Timeout reports whether the error is a timeout (never: GBC has no
// deadlines).
func (e *OpError) Timeout() bool { return false }

// Temporary reports whether the error is temporary (never).
func (e *OpError) Temporary() bool { return false }

// An AddrError reports a malformed address.
type AddrError struct {
	Err  string
	Addr string
}

func (e *AddrError) Error() string {
	s := e.Err
	if e.Addr != "" {
		s = "address " + e.Addr + ": " + s
	}
	return s
}

func (e *AddrError) Timeout() bool   { return false }
func (e *AddrError) Temporary() bool { return false }

// UnknownNetworkError reports a network name GBC does not support.
type UnknownNetworkError string

func (e UnknownNetworkError) Error() string   { return "unknown network " + string(e) }
func (e UnknownNetworkError) Timeout() bool   { return false }
func (e UnknownNetworkError) Temporary() bool { return false }

// DNSError represents a failed name lookup. GBC has no resolver: names
// other than "localhost" fail.
type DNSError struct {
	Err        string // description of the error
	Name       string // name looked for
	IsNotFound bool   // the name was not found
}

func (e *DNSError) Error() string   { return "lookup " + e.Name + ": " + e.Err }
func (e *DNSError) Timeout() bool   { return false }
func (e *DNSError) Temporary() bool { return false }

// A SyscallError records the system call that failed and its error
// number (Go's *os.SyscallError).
type SyscallError struct {
	Syscall string
	Errno   int
}

func (e *SyscallError) Error() string { return e.Syscall + ": " + errnoText(e.Errno) }

//gbc:param call=own
func syscallErr(call string, errno int) error {
	return &SyscallError{Syscall: call, Errno: errno}
}

// errnoText is Go's text for the error numbers socket calls return.
func errnoText(e int) string {
	switch e {
	case 1:
		return "operation not permitted"
	case 4:
		return "interrupted system call"
	case 9:
		return "bad file descriptor"
	case 11:
		return "resource temporarily unavailable"
	case 13:
		return "permission denied"
	case 22:
		return "invalid argument"
	case 24:
		return "too many open files"
	case 32:
		return "broken pipe"
	case 93:
		return "protocol not supported"
	case 97:
		return "address family not supported by protocol"
	case 98:
		return "address already in use"
	case 99:
		return "cannot assign requested address"
	case 100:
		return "network is down"
	case 101:
		return "network is unreachable"
	case 103:
		return "software caused connection abort"
	case 104:
		return "connection reset by peer"
	case 105:
		return "no buffer space available"
	case 107:
		return "transport endpoint is not connected"
	case 110:
		return "connection timed out"
	case 111:
		return "connection refused"
	case 113:
		return "no route to host"
	}
	return "errno " + itoa(e)
}

// TCPAddr represents the address of a TCP end point.
type TCPAddr struct {
	IP   IP
	Port int
	Zone string // IPv6 scoped addressing zone
}

// Network returns the address's network name, "tcp".
func (a *TCPAddr) Network() string {
	// Go's Network does not dereference a: a nil-able receiver (0058).
	if a == nil {
		return "tcp"
	}
	return "tcp"
}

// String returns the address as host:port ("[::1]:80" for IPv6).
func (a *TCPAddr) String() string {
	if a == nil {
		return "<nil>"
	}
	ip := ""
	if len(a.IP) != 0 {
		ip = a.IP.String()
	}
	if a.Zone != "" {
		ip += "%" + a.Zone
	}
	return JoinHostPort(ip, itoa(a.Port))
}

// IPAddr represents the address of an IP end point (M75 T10:
// httptrace.DNSDoneInfo's addresses).
type IPAddr struct {
	IP   IP
	Zone string // IPv6 scoped addressing zone
}

// Network returns the address's network name, "ip".
func (a *IPAddr) Network() string {
	// Go's Network does not dereference a: a nil-able receiver (0058).
	if a == nil {
		return "ip"
	}
	return "ip"
}

// String returns the address's IP, with "%zone" when it has one.
func (a *IPAddr) String() string {
	if a == nil {
		return "<nil>"
	}
	ip := ""
	if len(a.IP) != 0 {
		ip = a.IP.String()
	}
	if a.Zone != "" {
		return ip + "%" + a.Zone
	}
	return ip
}

// AddrPort-free copy of a.
func (a *TCPAddr) dup() *TCPAddr {
	var ip IP
	if len(a.IP) != 0 {
		ip = make(IP, len(a.IP))
		copy(ip, a.IP)
	}
	return &TCPAddr{IP: ip, Port: a.Port, Zone: a.Zone}
}

// SplitHostPort splits a network address of the form "host:port",
// "host%zone:port", "[host]:port" or "[host%zone]:port" into host or
// host%zone and port.
func SplitHostPort(hostport string) (host, port string, err error) {
	const (
		missingPort   = "missing port in address"
		tooManyColons = "too many colons in address"
	)
	j, k := 0, 0
	i := last(hostport, ':')
	if i < 0 {
		return "", "", &AddrError{Err: missingPort, Addr: hostport}
	}
	if hostport[0] == '[' {
		end := byteIndex(hostport, ']')
		if end < 0 {
			return "", "", &AddrError{Err: "missing ']' in address", Addr: hostport}
		}
		switch end + 1 {
		case len(hostport):
			return "", "", &AddrError{Err: missingPort, Addr: hostport}
		case i:
		default:
			if hostport[end+1] == ':' {
				return "", "", &AddrError{Err: tooManyColons, Addr: hostport}
			}
			return "", "", &AddrError{Err: missingPort, Addr: hostport}
		}
		host = hostport[1:end]
		j, k = 1, end+1
	} else {
		host = hostport[:i]
		if byteIndex(host, ':') >= 0 {
			return "", "", &AddrError{Err: tooManyColons, Addr: hostport}
		}
	}
	if byteIndex(hostport[j:], '[') >= 0 {
		return "", "", &AddrError{Err: "unexpected '[' in address", Addr: hostport}
	}
	if byteIndex(hostport[k:], ']') >= 0 {
		return "", "", &AddrError{Err: "unexpected ']' in address", Addr: hostport}
	}
	port = hostport[i+1:]
	return host, port, nil
}

// JoinHostPort combines host and port into a network address of the
// form "host:port"; a host containing a colon is enclosed in brackets.
func JoinHostPort(host, port string) string {
	if byteIndex(host, ':') >= 0 {
		return "[" + host + "]:" + port
	}
	return host + ":" + port
}

func byteIndex(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func last(s string, c byte) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// endpoint is a resolved address: the IP to use for the socket (4 or 16
// bytes), its family, and the address to report (whose IP is nil when
// the host was empty, as in Go's errors).
type endpoint struct {
	ip     IP
	family int // 4 or 6
	dual   bool
	addr   *TCPAddr
}

// resolve resolves network and address for listen (passive) or dial.
func resolve(network, address string, passive bool) (endpoint, error) {
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return endpoint{}, UnknownNetworkError(network)
	}
	host, port, err := SplitHostPort(address)
	if err != nil {
		return endpoint{}, err
	}
	p, err := parsePort(network, port)
	if err != nil {
		return endpoint{}, err
	}
	zone := ""
	if i := last(host, '%'); i >= 0 {
		zone = host[i+1:]
		host = host[:i]
	}
	if host == "" {
		if network == "tcp4" || network == "tcp" && (!passive || !sysHasIPv6()) {
			ip := IP{0, 0, 0, 0}
			if !passive {
				ip = IP{127, 0, 0, 1}
			}
			return endpoint{ip: ip, family: 4, addr: &TCPAddr{Port: p}}, nil
		}
		ip := make(IP, IPv6len)
		if !passive {
			ip[15] = 1
		}
		return endpoint{ip: ip, family: 6, dual: network == "tcp", addr: &TCPAddr{Port: p}}, nil
	}
	var ip IP
	if host == "localhost" {
		if network == "tcp6" {
			ip = make(IP, IPv6len)
			ip[15] = 1
		} else {
			ip = IPv4(127, 0, 0, 1)
		}
	} else {
		ip = ParseIP(host)
		if ip == nil {
			return endpoint{}, &DNSError{Err: "no such host (GBC resolves only numeric addresses and localhost)", Name: host, IsNotFound: true}
		}
	}
	if is4(ip) && network != "tcp6" {
		return endpoint{ip: ip.To4(), family: 4, addr: &TCPAddr{IP: ip.To4(), Port: p}}, nil
	}
	if !is4(ip) && network != "tcp4" {
		return endpoint{ip: ip.To16(), family: 6, addr: &TCPAddr{IP: ip.To16(), Port: p, Zone: zone}}, nil
	}
	return endpoint{}, &AddrError{Err: "no suitable address found", Addr: host}
}

// parsePort parses a decimal port or the service names http and https.
func parsePort(network, port string) (int, error) {
	if port == "" {
		return 0, nil
	}
	n := 0
	for i := 0; i < len(port); i++ {
		c := port[i]
		if c < '0' || c > '9' {
			switch port {
			case "http":
				return 80, nil
			case "https":
				return 443, nil
			}
			return 0, &DNSError{Err: "unknown port", Name: network + "/" + port, IsNotFound: true}
		}
		n = n*10 + int(c-'0')
		if n > 65535 {
			return 0, &AddrError{Err: "invalid port", Addr: port}
		}
	}
	return n, nil
}

// ResolveTCPAddr returns an address of TCP end point (numeric hosts and
// localhost only).
func ResolveTCPAddr(network, address string) (*TCPAddr, error) {
	switch network {
	case "tcp", "tcp4", "tcp6":
	case "": // a hint wildcard for Go 1.0 undocumented behavior
		network = "tcp"
	default:
		return nil, UnknownNetworkError(network)
	}
	ip, zone, port, err := resolveInet(network, address)
	if err != nil {
		return nil, err
	}
	return &TCPAddr{IP: ip, Port: port, Zone: zone}, nil
}

// addrOf returns the local (or peer) address of the socket fd.
func addrOf(fd int, peer bool) *TCPAddr {
	b := sysAddr(fd, peer)
	if len(b) < 2 {
		return &TCPAddr{}
	}
	ip := make(IP, len(b)-2)
	copy(ip, b[2:])
	if len(ip) == IPv6len && is4(ip) {
		ip = ip.To4()
	}
	return &TCPAddr{IP: ip, Port: int(b[0])<<8 | int(b[1])}
}

// Listen announces on the local network address. The network must be
// "tcp", "tcp4" or "tcp6". An empty host listens on all local
// addresses (both IPv4 and IPv6 for "tcp"); port 0 picks a port, which
// Addr reports.
func Listen(network, address string) (Listener, error) {
	l, err := listenTCP(network, address)
	if err != nil {
		return nil, err
	}
	return l, nil
}

// listenTCP is Listen returning the concrete *TCPListener.
func listenTCP(network, address string) (*TCPListener, error) {
	ep, err := resolve(network, address, true)
	if err != nil {
		return nil, &OpError{Op: "listen", Net: network, Err: err}
	}
	fd := sysSocket(ep.family, ep.dual)
	if fd < 0 {
		return nil, &OpError{Op: "listen", Net: network, Addr: ep.addr, Err: syscallErr("socket", -fd)}
	}
	if r := sysBind(fd, ep.ip, ep.addr.Port); r < 0 {
		sysClose(fd)
		return nil, &OpError{Op: "listen", Net: network, Addr: ep.addr, Err: syscallErr("bind", -r)}
	}
	if r := sysListen(fd); r < 0 {
		sysClose(fd)
		return nil, &OpError{Op: "listen", Net: network, Addr: ep.addr, Err: syscallErr("listen", -r)}
	}
	return &TCPListener{h: fd + 1, network: network, laddr: addrOf(fd, false)}, nil
}

// Dial connects to the address on the named network ("tcp", "tcp4" or
// "tcp6").
func Dial(network, address string) (Conn, error) {
	ep, err := resolve(network, address, false)
	if err != nil {
		return nil, &OpError{Op: "dial", Net: network, Err: err}
	}
	fd := sysSocket(ep.family, false)
	if fd < 0 {
		return nil, &OpError{Op: "dial", Net: network, Addr: ep.addr, Err: syscallErr("socket", -fd)}
	}
	if r := sysConnect(fd, ep.ip, ep.addr.Port); r < 0 {
		sysClose(fd)
		return nil, &OpError{Op: "dial", Net: network, Addr: ep.addr, Err: syscallErr("connect", -r)}
	}
	return newConn(fd, network), nil
}

func newConn(fd int, network string) *TCPConn {
	return &TCPConn{h: fd + 1, network: network, laddr: addrOf(fd, false), raddr: addrOf(fd, true)}
}

// TCPListener is a TCP network listener. It owns its socket, which is
// closed when the listener is destroyed.
type TCPListener struct {
	h       int // descriptor + 1
	network string
	laddr   *TCPAddr
	closed  atomic.Bool
}

// Accept waits for the next connection and returns it.
func (l *TCPListener) Accept() (Conn, error) {
	c, err := l.AcceptTCP()
	if err != nil {
		return nil, err
	}
	return c, nil
}

// AcceptTCP waits for the next connection and returns it as a
// *TCPConn.
func (l *TCPListener) AcceptTCP() (*TCPConn, error) {
	if l.closed.Load() {
		return nil, &OpError{Op: "accept", Net: l.network, Addr: l.laddr.dup(), Err: ErrClosed}
	}
	fd := sysAccept(l.h - 1)
	if fd < 0 {
		if l.closed.Load() {
			return nil, &OpError{Op: "accept", Net: l.network, Addr: l.laddr.dup(), Err: ErrClosed}
		}
		return nil, &OpError{Op: "accept", Net: l.network, Addr: l.laddr.dup(), Err: syscallErr("accept", -fd)}
	}
	return newConn(fd, l.network), nil
}

// Close stops listening: a blocked Accept returns an error wrapping
// ErrClosed. The socket is released when the listener is destroyed.
func (l *TCPListener) Close() error {
	if !l.closed.CompareAndSwap(false, true) {
		return &OpError{Op: "close", Net: l.network, Addr: l.laddr.dup(), Err: ErrClosed}
	}
	sysShutdown(l.h - 1)
	return nil
}

// Addr returns the listener's network address.
func (l *TCPListener) Addr() Addr { return l.laddr.dup() }

// Drop closes the socket.
//
//gbc:drop
func (l *TCPListener) Drop() {
	if l.h != 0 {
		sysClose(l.h - 1)
		l.h = 0
	}
}

// TCPConn is a TCP network connection. It owns its socket, which is
// closed when the connection is destroyed.
type TCPConn struct {
	h            int // descriptor + 1
	network      string
	laddr, raddr *TCPAddr
	closed       atomic.Bool
}

func (c *TCPConn) opErr(op string, err error) error {
	return &OpError{Op: op, Net: c.network, Source: c.laddr.dup(), Addr: c.raddr.dup(), Err: err}
}

// Read reads up to len(b) bytes; at the end of the stream it returns
// 0, io.EOF.
func (c *TCPConn) Read(b []byte) (int, error) {
	if c.closed.Load() {
		return 0, c.opErr("read", ErrClosed)
	}
	if len(b) == 0 {
		return 0, nil
	}
	n := sysRead(c.h-1, b)
	if n < 0 {
		if c.closed.Load() {
			return 0, c.opErr("read", ErrClosed)
		}
		return 0, c.opErr("read", syscallErr("read", -n))
	}
	if n == 0 {
		if c.closed.Load() {
			return 0, c.opErr("read", ErrClosed)
		}
		return 0, io.EOF
	}
	return n, nil
}

// Write writes all of b.
func (c *TCPConn) Write(b []byte) (int, error) {
	if c.closed.Load() {
		return 0, c.opErr("write", ErrClosed)
	}
	n := sysWrite(c.h-1, b)
	if n < 0 {
		if c.closed.Load() {
			return 0, c.opErr("write", ErrClosed)
		}
		return 0, c.opErr("write", syscallErr("write", -n))
	}
	if n < len(b) {
		return n, c.opErr("write", io.ErrShortWrite)
	}
	return n, nil
}

// Close shuts the connection down: blocked and later calls return
// errors (Read: ErrClosed). The socket is released when the connection
// is destroyed.
func (c *TCPConn) Close() error {
	if !c.closed.CompareAndSwap(false, true) {
		return c.opErr("close", ErrClosed)
	}
	sysShutdown(c.h - 1)
	return nil
}

// LocalAddr returns the local network address.
func (c *TCPConn) LocalAddr() Addr { return c.laddr.dup() }

// RemoteAddr returns the remote network address.
func (c *TCPConn) RemoteAddr() Addr { return c.raddr.dup() }

// Drop closes the socket.
//
//gbc:drop
func (c *TCPConn) Drop() {
	if c.h != 0 {
		sysClose(c.h - 1)
		c.h = 0
	}
}
