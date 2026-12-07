//go:build gbc

// Copyright 2016 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package httptrace

// GBC syntax (M75 T10, docs/design/0069-net-extras.md decision 7 as
// amended 2026-12-06): the hooks are lock-guarded closures.

import (
	"context"
	"net/textproto"
)

// ClientTrace is a set of hooks to run at various stages of an outgoing
// HTTP request. Any particular hook may be nil. Functions may be
// called concurrently from different goroutines and some may be called
// after the request has completed or failed. (GBC: the calls of one
// hook are serialized by its lock; a hook must not use the hook it is
// stored in.)
//
// ClientTrace currently traces a single HTTP request & response
// during a single round trip and has no hooks that span a series
// of redirected requests.
//
// See https://go.dev/blog/http-tracing for more.
type ClientTrace struct {
	// GetConn is called before a connection is created or
	// retrieved from an idle pool. The hostPort is the
	// "host:port" of the target or proxy. GetConn is called even
	// if there's already an idle cached connection available.
	GetConn mutex[*func(hostPort string)]

	// GotConn is called after a successful connection is
	// obtained. There is no hook for failure to obtain a
	// connection; instead, use the error from
	// Transport.RoundTrip.
	GotConn mutex[*func(info GotConnInfo)]

	// PutIdleConn is called when the connection is returned to
	// the idle pool. (GBC: never; no idle pool.)
	PutIdleConn mutex[*func(err error)]

	// GotFirstResponseByte is called when the first byte of the response
	// headers is available.
	GotFirstResponseByte mutex[*func()]

	// Got100Continue is called if the server replies with a "100
	// Continue" response. (GBC: never.)
	Got100Continue mutex[*func()]

	// Got1xxResponse is called for each 1xx informational response header
	// returned before the final non-1xx response. (GBC: never.)
	Got1xxResponse mutex[*func(code int, header textproto.MIMEHeader) error]

	// DNSStart is called when a DNS lookup begins. (GBC: never.)
	DNSStart mutex[*func(info DNSStartInfo)]

	// DNSDone is called when a DNS lookup ends. (GBC: never.)
	DNSDone mutex[*func(info DNSDoneInfo)]

	// ConnectStart is called when a new connection's Dial begins.
	ConnectStart mutex[*func(network string, addr string)]

	// ConnectDone is called when a new connection's Dial
	// completes. The provided err indicates whether the
	// connection completed successfully.
	ConnectDone mutex[*func(network string, addr string, err error)]

	// TLSHandshakeStart is called when the TLS handshake is started.
	// (GBC: never; no TLS.)
	TLSHandshakeStart mutex[*func()]

	// WroteHeaderField is called after the Transport has written
	// each request header. (GBC: never.)
	WroteHeaderField mutex[*func(key string, value []string)]

	// WroteHeaders is called after the Transport has written
	// all request headers.
	WroteHeaders mutex[*func()]

	// Wait100Continue is called if the Request specified
	// "Expect: 100-continue" and the Transport has written the
	// request headers but is waiting for "100 Continue" from the
	// server before writing the request body. (GBC: never.)
	Wait100Continue mutex[*func()]

	// WroteRequest is called with the result of writing the
	// request and any body.
	WroteRequest mutex[*func(info WroteRequestInfo)]
}

// VisitClientTrace calls f with the [ClientTrace] of ctx, if it has
// one. (GBC only: Go's ContextClientTrace returns a pointer into the
// context, which GBC cannot hand out; GBC's net/http calls the hooks
// through VisitClientTrace.)
func VisitClientTrace(ctx ref[context.Context], f func(t ref[ClientTrace])) {
	v := ctx.Value(clientEventContextKey{})
	switch t := v.(type) {
	case *ClientTrace:
		f(t)
	}
}

// WithClientTrace returns a new context based on the provided parent
// ctx. HTTP client requests made with the returned context will use
// the provided trace hooks, in addition to any previous hooks
// registered with ctx. Any hooks defined in the provided trace will
// be called first.
func WithClientTrace(ctx context.Context, trace *ClientTrace) context.Context {
	if trace == nil {
		panic("nil trace")
	}
	VisitClientTrace(&ctx, func(old ref[ClientTrace]) {
		compose(mut(*trace), old, &ctx)
	})
	return context.WithValue(ctx, clientEventContextKey{}, trace)
}

// compose makes each hook of t that old (ctx's trace) also has call
// t's own hook (if any) and then the older one, which is looked up in
// a handle of ctx when called. Arguments are copied for the older hook.
func compose(t mut[ClientTrace], old ref[ClientTrace], ctx ref[context.Context]) {
	if *old.GetConn.Lock() != nil {
		cur := take(*t.GetConn.Lock())
		oc := clone(ctx)
		*t.GetConn.Lock() = &func(hostPort string) {
			old_hostPort := clone(hostPort)
			if cur != nil {
				cur(hostPort)
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.GetConn.Lock()
				if *g != nil {
					(*g)(clone(old_hostPort))
				}
			})
		}
	}
	if *old.GotConn.Lock() != nil {
		cur := take(*t.GotConn.Lock())
		oc := clone(ctx)
		*t.GotConn.Lock() = &func(info GotConnInfo) {
			old_info := copyConnInfo(&info)
			if cur != nil {
				cur(info)
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.GotConn.Lock()
				if *g != nil {
					(*g)(copyConnInfo(&old_info))
				}
			})
		}
	}
	if *old.PutIdleConn.Lock() != nil {
		cur := take(*t.PutIdleConn.Lock())
		oc := clone(ctx)
		*t.PutIdleConn.Lock() = &func(err error) {
			old_err := copyErr(&err)
			if cur != nil {
				cur(err)
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.PutIdleConn.Lock()
				if *g != nil {
					(*g)(copyErr(&old_err))
				}
			})
		}
	}
	if *old.GotFirstResponseByte.Lock() != nil {
		cur := take(*t.GotFirstResponseByte.Lock())
		oc := clone(ctx)
		*t.GotFirstResponseByte.Lock() = &func() {
			if cur != nil {
				cur()
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.GotFirstResponseByte.Lock()
				if *g != nil {
					(*g)()
				}
			})
		}
	}
	if *old.Got100Continue.Lock() != nil {
		cur := take(*t.Got100Continue.Lock())
		oc := clone(ctx)
		*t.Got100Continue.Lock() = &func() {
			if cur != nil {
				cur()
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.Got100Continue.Lock()
				if *g != nil {
					(*g)()
				}
			})
		}
	}
	if *old.Got1xxResponse.Lock() != nil {
		cur := take(*t.Got1xxResponse.Lock())
		oc := clone(ctx)
		*t.Got1xxResponse.Lock() = &func(code int, header textproto.MIMEHeader) error {
			old_code := code
			old_header := clone(header)
			if cur != nil {
				if err := cur(code, header); err != nil {
					return err
				}
			}
			var r error
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.Got1xxResponse.Lock()
				if *g != nil {
					r = (*g)(old_code, clone(old_header))
				}
			})
			return r
		}
	}
	if *old.DNSStart.Lock() != nil {
		cur := take(*t.DNSStart.Lock())
		oc := clone(ctx)
		*t.DNSStart.Lock() = &func(info DNSStartInfo) {
			old_info := clone(info)
			if cur != nil {
				cur(info)
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.DNSStart.Lock()
				if *g != nil {
					(*g)(clone(old_info))
				}
			})
		}
	}
	if *old.DNSDone.Lock() != nil {
		cur := take(*t.DNSDone.Lock())
		oc := clone(ctx)
		*t.DNSDone.Lock() = &func(info DNSDoneInfo) {
			old_info := DNSDoneInfo{Addrs: clone(info.Addrs), Err: copyErr(&info.Err), Coalesced: info.Coalesced}
			if cur != nil {
				cur(info)
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.DNSDone.Lock()
				if *g != nil {
					(*g)(DNSDoneInfo{Addrs: clone(old_info.Addrs), Err: copyErr(&old_info.Err), Coalesced: old_info.Coalesced})
				}
			})
		}
	}
	if *old.ConnectStart.Lock() != nil {
		cur := take(*t.ConnectStart.Lock())
		oc := clone(ctx)
		*t.ConnectStart.Lock() = &func(network string, addr string) {
			old_network := clone(network)
			old_addr := clone(addr)
			if cur != nil {
				cur(network, addr)
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.ConnectStart.Lock()
				if *g != nil {
					(*g)(clone(old_network), clone(old_addr))
				}
			})
		}
	}
	if *old.ConnectDone.Lock() != nil {
		cur := take(*t.ConnectDone.Lock())
		oc := clone(ctx)
		*t.ConnectDone.Lock() = &func(network string, addr string, err error) {
			old_network := clone(network)
			old_addr := clone(addr)
			old_err := copyErr(&err)
			if cur != nil {
				cur(network, addr, err)
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.ConnectDone.Lock()
				if *g != nil {
					(*g)(clone(old_network), clone(old_addr), copyErr(&old_err))
				}
			})
		}
	}
	if *old.TLSHandshakeStart.Lock() != nil {
		cur := take(*t.TLSHandshakeStart.Lock())
		oc := clone(ctx)
		*t.TLSHandshakeStart.Lock() = &func() {
			if cur != nil {
				cur()
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.TLSHandshakeStart.Lock()
				if *g != nil {
					(*g)()
				}
			})
		}
	}
	if *old.WroteHeaderField.Lock() != nil {
		cur := take(*t.WroteHeaderField.Lock())
		oc := clone(ctx)
		*t.WroteHeaderField.Lock() = &func(key string, value []string) {
			old_key := clone(key)
			old_value := clone(value)
			if cur != nil {
				cur(key, value)
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.WroteHeaderField.Lock()
				if *g != nil {
					(*g)(clone(old_key), clone(old_value))
				}
			})
		}
	}
	if *old.WroteHeaders.Lock() != nil {
		cur := take(*t.WroteHeaders.Lock())
		oc := clone(ctx)
		*t.WroteHeaders.Lock() = &func() {
			if cur != nil {
				cur()
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.WroteHeaders.Lock()
				if *g != nil {
					(*g)()
				}
			})
		}
	}
	if *old.Wait100Continue.Lock() != nil {
		cur := take(*t.Wait100Continue.Lock())
		oc := clone(ctx)
		*t.Wait100Continue.Lock() = &func() {
			if cur != nil {
				cur()
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.Wait100Continue.Lock()
				if *g != nil {
					(*g)()
				}
			})
		}
	}
	if *old.WroteRequest.Lock() != nil {
		cur := take(*t.WroteRequest.Lock())
		oc := clone(ctx)
		*t.WroteRequest.Lock() = &func(info WroteRequestInfo) {
			old_info := WroteRequestInfo{Err: copyErr(&info.Err)}
			if cur != nil {
				cur(info)
			}
			VisitClientTrace(&oc, func(ot ref[ClientTrace]) {
				g := ot.WroteRequest.Lock()
				if *g != nil {
					(*g)(WroteRequestInfo{Err: copyErr(&old_info.Err)})
				}
			})
		}
	}
}
