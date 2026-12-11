//go:build !gbc

package http

// Go twins of trace_gbc.go (M75 T10): their signatures, for the Go
// code that calls them.

import "net"

//gbc:param req=ref hostPort=ref
func traceGetConn(req *Request, hostPort string) {}

//gbc:param req=ref network=ref addr=ref
func traceConnectStart(req *Request, network, addr string) {}

//gbc:param req=ref network=ref addr=ref err=ref
func traceConnectDone(req *Request, network, addr string, err error) {}

//gbc:param req=ref c=ref
func traceGotConn(req *Request, c net.Conn) {}

//gbc:param req=ref
func traceWroteHeaders(req *Request) {}

//gbc:param req=ref err=ref
func traceWroteRequest(req *Request, err error) {}

//gbc:param req=ref
func traceGotFirstResponseByte(req *Request) {}

// Go twin of transport_gbc.go's defaultRoundTrip (M99 T9).
//
//gbc:param req=ref
func defaultRoundTrip(req *Request) (*Response, error) { return nil, nil }
