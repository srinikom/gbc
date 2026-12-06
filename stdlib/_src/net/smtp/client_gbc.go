//go:build gbc

// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package smtp

// GBC syntax (M75 T5): a Client shares its state with the writer Data
// returns (arc[mutex[client]]); the methods are Go's, written as calls
// of smtp.go's.

import (
	"errors"
	"io"
	"net"
)

// A Client represents a client connection to an SMTP server.
type Client struct {
	s arc[mutex[client]]
}

// Dial returns a new [Client] connected to an SMTP server at addr.
// The addr must include a port, as in "mail.example.com:smtp".
func Dial(addr string) (*Client, error) {
	c, err := dialClient(&addr)
	if err != nil {
		return nil, err
	}
	return new(Client{s: arc(mutex(take(*c)))}), nil
}

// NewClient returns a new [Client] using an existing connection and host as a
// server name to be used when authenticating.
func NewClient(conn net.Conn, host string) (*Client, error) {
	c, err := newClient(conn, &host)
	if err != nil {
		return nil, err
	}
	return new(Client{s: arc(mutex(take(*c)))}), nil
}

// Close closes the connection.
func (c ref[Client]) Close() error {
	g := c.s.Lock()
	return g.close()
}

// Hello sends a HELO or EHLO to the server as the given host name.
// Calling this method is only necessary if the client needs control
// over the host name used. The client will introduce itself as "localhost"
// automatically otherwise. If Hello is called, it must be called before
// any of the other methods.
func (c ref[Client]) Hello(localName string) error {
	g := c.s.Lock()
	return g.setHello(&localName)
}

// Verify checks the validity of an email address on the server.
// If Verify returns nil, the address is valid. A non-nil return
// does not necessarily indicate an invalid address. Many servers
// will not verify addresses for security reasons.
func (c ref[Client]) Verify(addr string) error {
	g := c.s.Lock()
	return g.verify(&addr)
}

// Auth authenticates a client using the provided authentication mechanism.
// A failed authentication closes the connection.
// Only servers that advertise the AUTH extension support this function.
func (c ref[Client]) Auth(a Auth) error {
	g := c.s.Lock()
	return g.doAuth(&a)
}

// Mail issues a MAIL command to the server using the provided email address.
// If the server supports the 8BITMIME extension, Mail adds the BODY=8BITMIME
// parameter. If the server supports the SMTPUTF8 extension, Mail adds the
// SMTPUTF8 parameter.
// This initiates a mail transaction and is followed by one or more [Client.Rcpt] calls.
func (c ref[Client]) Mail(from string) error {
	g := c.s.Lock()
	return g.mail(&from)
}

// Rcpt issues a RCPT command to the server using the provided email address.
// A call to Rcpt must be preceded by a call to [Client.Mail] and may be followed by
// a [Client.Data] call or another Rcpt call.
func (c ref[Client]) Rcpt(to string) error {
	g := c.s.Lock()
	return g.rcpt(&to)
}

// dataCloser is the writer Data returns: it dot-encodes what is
// written to it and sends it at Close.
type dataCloser struct {
	c   arc[mutex[client]]
	enc mutex[dataState]
}

type dataState struct {
	d      dotEncoder
	closed bool
}

func (d ref[dataCloser]) Write(p view[byte]) (int, error) {
	g := d.enc.Lock()
	if g.closed {
		return 0, errors.New("smtp: write after Close")
	}
	b := append([]byte{}, p...)
	g.d.write(b[:])
	return len(p), nil
}

func (d mut[dataCloser]) Close() error {
	var out []byte
	{
		g := d.enc.Lock()
		if g.closed {
			return errors.New("smtp: Close called twice")
		}
		g.closed = true
		out = g.d.close()
	}
	cg := d.c.Lock()
	return cg.endData(out[:])
}

// Data issues a DATA command to the server and returns a writer that
// can be used to write the mail headers and body. The caller should
// close the writer before calling any more methods on c. A call to
// Data must be preceded by one or more calls to [Client.Rcpt].
func (c ref[Client]) Data() (io.WriteCloser, error) {
	{
		g := c.s.Lock()
		if err := g.startData(); err != nil {
			return nil, err
		}
	}
	var w io.WriteCloser = new(dataCloser{c: clone(c.s), enc: mutex(dataState{})})
	return w, nil
}

// Extension reports whether an extension is support by the server.
// The extension name is case-insensitive. If the extension is supported,
// Extension also returns a string that contains any parameters the
// server specifies for the extension.
func (c ref[Client]) Extension(ext string) (bool, string) {
	g := c.s.Lock()
	return g.extension(ext)
}

// Reset sends the RSET command to the server, aborting the current mail
// transaction.
func (c ref[Client]) Reset() error {
	g := c.s.Lock()
	return g.reset()
}

// Noop sends the NOOP command to the server. It does nothing but check
// that the connection to the server is okay.
func (c ref[Client]) Noop() error {
	g := c.s.Lock()
	return g.noop()
}

// Quit sends the QUIT command and closes the connection to the server.
func (c ref[Client]) Quit() error {
	g := c.s.Lock()
	return g.quit()
}
