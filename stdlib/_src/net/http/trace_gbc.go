//go:build gbc

package http

// GBC syntax (M75 T10, docs/design/0069-net-extras.md decision 8): the
// client's calls of the httptrace hooks of the request's context (Go
// twins in trace.go). Each call takes the hook's lock.

import (
	"errors"
	"net"
	"net/http/httptrace"
)

func traceGetConn(req ref[Request], hostPort ref[string]) {
	if req.ctx == nil {
		return
	}
	httptrace.VisitClientTrace(&req.ctx, func(t ref[httptrace.ClientTrace]) {
		g := t.GetConn.Lock()
		if *g != nil {
			(*g)(clone(*hostPort))
		}
	})
}

func traceConnectStart(req ref[Request], network ref[string], addr ref[string]) {
	if req.ctx == nil {
		return
	}
	httptrace.VisitClientTrace(&req.ctx, func(t ref[httptrace.ClientTrace]) {
		g := t.ConnectStart.Lock()
		if *g != nil {
			(*g)(clone(*network), clone(*addr))
		}
	})
}

func traceConnectDone(req ref[Request], network ref[string], addr ref[string], err ref[error]) {
	if req.ctx == nil {
		return
	}
	httptrace.VisitClientTrace(&req.ctx, func(t ref[httptrace.ClientTrace]) {
		g := t.ConnectDone.Lock()
		if *g != nil {
			(*g)(clone(*network), clone(*addr), traceErr(err))
		}
	})
}

func traceGotConn(req ref[Request], c ref[net.Conn]) {
	if req.ctx == nil {
		return
	}
	httptrace.VisitClientTrace(&req.ctx, func(t ref[httptrace.ClientTrace]) {
		g := t.GotConn.Lock()
		if *g != nil {
			(*g)(httptrace.GotConnInfo{Conn: snapshotConn(c)})
		}
	})
}

func traceWroteHeaders(req ref[Request]) {
	if req.ctx == nil {
		return
	}
	httptrace.VisitClientTrace(&req.ctx, func(t ref[httptrace.ClientTrace]) {
		g := t.WroteHeaders.Lock()
		if *g != nil {
			(*g)()
		}
	})
}

func traceWroteRequest(req ref[Request], err ref[error]) {
	if req.ctx == nil {
		return
	}
	httptrace.VisitClientTrace(&req.ctx, func(t ref[httptrace.ClientTrace]) {
		g := t.WroteRequest.Lock()
		if *g != nil {
			(*g)(httptrace.WroteRequestInfo{Err: traceErr(err)})
		}
	})
}

func traceGotFirstResponseByte(req ref[Request]) {
	if req.ctx == nil {
		return
	}
	httptrace.VisitClientTrace(&req.ctx, func(t ref[httptrace.ClientTrace]) {
		g := t.GotFirstResponseByte.Lock()
		if *g != nil {
			(*g)()
		}
	})
}

// traceErr is err for a hook: the same message (the client returns err
// itself; GBC errors are not cloneable).
func traceErr(err ref[error]) error {
	if *err == nil {
		return nil
	}
	return errors.New(err.Error())
}

// snapshotConn is GotConnInfo.Conn: a snapshot of the connection's
// addresses (the client owns the connection).
func snapshotConn(c ref[net.Conn]) net.Conn {
	l, r := c.LocalAddr(), c.RemoteAddr()
	return new(traceConn{lnet: l.Network(), laddr: l.String(), rnet: r.Network(), raddr: r.String()})
}

type traceConn struct {
	lnet, laddr, rnet, raddr string
}

type traceAddr struct{ network, s string }

func (a ref[traceAddr]) Network() string { return clone(a.network) }
func (a ref[traceAddr]) String() string  { return clone(a.s) }

var errTraceConn = errors.New("http: httptrace.GotConnInfo.Conn is a snapshot of the connection's addresses")

func (c ref[traceConn]) Read(b mutview[byte]) (int, error) { return 0, errTraceConn }
func (c ref[traceConn]) Write(b view[byte]) (int, error)   { return 0, errTraceConn }
func (c ref[traceConn]) Close() error                      { return errTraceConn }
func (c ref[traceConn]) LocalAddr() net.Addr {
	return new(traceAddr{network: clone(c.lnet), s: clone(c.laddr)})
}
func (c ref[traceConn]) RemoteAddr() net.Addr {
	return new(traceAddr{network: clone(c.rnet), s: clone(c.raddr)})
}
