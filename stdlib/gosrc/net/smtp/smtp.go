// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package smtp implements the Simple Mail Transfer Protocol as defined in RFC 5321.
// It also implements the following extensions:
//
//	8BITMIME  RFC 1652
//	AUTH      RFC 2554
//	STARTTLS  RFC 3207
//
// Additional extensions may be handled by clients.
//
// The smtp package is frozen and is not accepting new features.
// Some external packages provide more functionality. See:
//
//	https://godoc.org/?q=smtp
//
// GBC (M75 T5, docs/design/0069-net-extras.md): Go 1.26.2's package
// with these edits. Client is GBC syntax (client_gbc.go): it shares
// its state (client, Go's Client) with the writer Data returns, which
// dot-encodes what is written to it and sends it at Close (Go writes
// through). There is no TLS: StartTLS and TLSConnectionState are not
// provided, ServerInfo.TLS is false, and SendMail returns an error when
// the server offers STARTTLS (Go starts TLS). Client.Text is not
// exported (the Client's methods use it).
package smtp

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"strings"
)

// client is Go's Client (GBC: without the connection, which Text
// owns, and without TLS).
type client struct {
	// Text is the textproto.Conn used by the Client. It is exported to allow for
	// clients to add extensions.
	Text *textproto.Conn
	// map of supported extensions
	serverName string
	ext        map[string]string
	// supported auth mechanisms
	auth       []string
	localName  string // the name to use in HELO/EHLO
	didHello   bool   // whether we've said HELO/EHLO
	helloError error  // the error from the hello
}

// dialClient is Dial.
func dialClient(addr string) (*client, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	host, _, _ := net.SplitHostPort(addr)
	return newClient(conn, host)
}

// newClient is NewClient.
func newClient(conn net.Conn, host string) (*client, error) {
	text := textproto.NewConn(conn)
	_, _, err := text.ReadResponse(220)
	if err != nil {
		text.Close()
		return nil, err
	}
	c := &client{Text: text, serverName: host, localName: "localhost"}
	return c, nil
}

// close is Close.
func (c *client) close() error {
	return c.Text.Close()
}

// hello runs a hello exchange if needed.
func (c *client) hello() error {
	if !c.didHello {
		c.didHello = true
		err := c.ehlo()
		if err != nil {
			c.helloError = c.helo()
		}
	}
	return dupErr(c.helloError)
}

// dupErr returns err again (GBC: an error has one owner; Go returns
// the stored error each time): a *textproto.Error as a copy, another
// error as an error with its message.
//
//gbc:param err=ref
func dupErr(err error) error {
	if err == nil {
		return nil
	}
	if te, ok := err.(*textproto.Error); ok {
		return &textproto.Error{Code: te.Code, Msg: te.Msg}
	}
	return errors.New(err.Error())
}

// setHello is Hello.
func (c *client) setHello(localName string) error {
	if err := validateLine(localName); err != nil {
		return err
	}
	if c.didHello {
		return errors.New("smtp: Hello called after other methods")
	}
	c.localName = localName
	return c.hello()
}

// cmd is a convenience function that sends a command and returns the response
func (c *client) cmd(expectCode int, format string, args ...any) (int, string, error) {
	id, err := c.Text.Cmd(format, args...)
	if err != nil {
		return 0, "", err
	}
	c.Text.StartResponse(id)
	code, msg, err := c.Text.ReadResponse(expectCode)
	c.Text.EndResponse(id)
	return code, msg, err
}

// helo sends the HELO greeting to the server. It should be used only when the
// server does not support ehlo.
func (c *client) helo() error {
	c.ext = nil
	_, _, err := c.cmd(250, "HELO %s", c.localName)
	return err
}

// ehlo sends the EHLO (extended hello) greeting to the server. It
// should be the preferred greeting for servers that support it.
func (c *client) ehlo() error {
	_, msg, err := c.cmd(250, "EHLO %s", c.localName)
	if err != nil {
		return err
	}
	ext := make(map[string]string)
	extList := strings.Split(msg, "\n")
	if len(extList) > 1 {
		for _, line := range extList[1:] {
			k, v, _ := strings.Cut(line, " ")
			ext[k] = v
		}
	}
	mechs, ok := ext["AUTH"]
	if ok {
		c.auth = strings.Split(mechs, " ")
	}
	c.ext = ext
	return err
}

// verify is Verify.
func (c *client) verify(addr string) error {
	if err := validateLine(addr); err != nil {
		return err
	}
	if err := c.hello(); err != nil {
		return err
	}
	_, _, err := c.cmd(250, "VRFY %s", addr)
	return err
}

// doAuth is Auth.
func (c *client) doAuth(a Auth) error {
	if err := c.hello(); err != nil {
		return err
	}
	auth := make([]string, len(c.auth))
	for i := range c.auth {
		//gbc:clone
		auth[i] = c.auth[i]
	}
	mech, resp, err := a.Start(&ServerInfo{c.serverName, false, auth})
	if err != nil {
		c.quit()
		return err
	}
	resp64 := make([]byte, base64.StdEncoding.EncodedLen(len(resp)))
	base64.StdEncoding.Encode(resp64, resp)
	code, msg64, err := c.cmd(0, "%s", strings.TrimSpace(fmt.Sprintf("AUTH %s %s", mech, resp64)))
	for err == nil {
		var msg []byte
		switch code {
		case 334:
			msg, err = base64.StdEncoding.DecodeString(msg64)
		case 235:
			// the last message isn't base64 because it isn't a challenge
			msg = []byte(msg64)
		default:
			err = &textproto.Error{Code: code, Msg: msg64}
		}
		if err == nil {
			resp, err = a.Next(msg, code == 334)
		}
		if err != nil {
			// abort the AUTH
			c.cmd(501, "*")
			c.quit()
			break
		}
		if resp == nil {
			break
		}
		resp64 = make([]byte, base64.StdEncoding.EncodedLen(len(resp)))
		base64.StdEncoding.Encode(resp64, resp)
		code, msg64, err = c.cmd(0, "%s", resp64)
	}
	return err
}

// mail is Mail.
func (c *client) mail(from string) error {
	if err := validateLine(from); err != nil {
		return err
	}
	if err := c.hello(); err != nil {
		return err
	}
	cmdStr := "MAIL FROM:<%s>"
	if c.ext != nil {
		if _, ok := c.ext["8BITMIME"]; ok {
			cmdStr += " BODY=8BITMIME"
		}
		if _, ok := c.ext["SMTPUTF8"]; ok {
			cmdStr += " SMTPUTF8"
		}
	}
	_, _, err := c.cmd(250, cmdStr, from)
	return err
}

// rcpt is Rcpt.
func (c *client) rcpt(to string) error {
	if err := validateLine(to); err != nil {
		return err
	}
	_, _, err := c.cmd(25, "RCPT TO:<%s>", to)
	return err
}

// startData sends DATA (Data).
func (c *client) startData() error {
	_, _, err := c.cmd(354, "DATA")
	return err
}

// endData sends the dot-encoded message and reads the reply (the Data
// writer's Close).
func (c *client) endData(encoded []byte) error {
	// encoded ends in ".\r\n", which PrintfLine adds back
	err := c.Text.PrintfLine("%s", string(encoded[:len(encoded)-2]))
	if err != nil {
		return err
	}
	_, _, err = c.Text.ReadResponse(250)
	return err
}

// sendMail is SendMail after the checks of its arguments.
func sendMail(addr string, a Auth, from string, to []string, msg []byte) error {
	c, err := dialClient(addr)
	if err != nil {
		return err
	}
	err = c.send(a, from, to, msg)
	c.close() // GBC: Go defers it
	return err
}

// send is SendMail's exchange on c.
func (c *client) send(a Auth, from string, to []string, msg []byte) error {
	var err error
	if err = c.hello(); err != nil {
		return err
	}
	if ok, _ := c.extension("STARTTLS"); ok {
		return errors.New("smtp: STARTTLS is not supported")
	}
	if a != nil && c.ext != nil {
		if _, ok := c.ext["AUTH"]; !ok {
			return errors.New("smtp: server doesn't support AUTH")
		}
		if err = c.doAuth(a); err != nil {
			return err
		}
	}
	if err = c.mail(from); err != nil {
		return err
	}
	for _, addr := range to {
		if err = c.rcpt(addr); err != nil {
			return err
		}
	}
	if err = c.startData(); err != nil {
		return err
	}
	var d dotEncoder
	d.write(msg)
	if err = c.endData(d.close()); err != nil {
		return err
	}
	return c.quit()
}

// SendMail connects to the server at addr, switches to TLS if
// possible, authenticates with the optional mechanism a if possible,
// and then sends an email from address from, to addresses to, with
// message msg.
// The addr must include a port, as in "mail.example.com:smtp".
//
// The addresses in the to parameter are the SMTP RCPT addresses.
//
// The msg parameter should be an RFC 822-style email with headers
// first, a blank line, and then the message body. The lines of msg
// should be CRLF terminated. The msg headers should usually include
// fields such as "From", "To", "Subject", and "Cc".  Sending "Bcc"
// messages is accomplished by including an email address in the to
// parameter but not including it in the msg headers.
//
// The SendMail function and the net/smtp package are low-level
// mechanisms and provide no support for DKIM signing, MIME
// attachments (see the mime/multipart package), or other mail
// functionality. Higher-level packages exist outside of the standard
// library.
//
// GBC: a server that offers STARTTLS gets an error (there is no TLS).
func SendMail(addr string, a Auth, from string, to []string, msg []byte) error {
	if err := validateLine(from); err != nil {
		return err
	}
	for _, recp := range to {
		if err := validateLine(recp); err != nil {
			return err
		}
	}
	return sendMail(addr, a, from, to, msg)
}

// extension is Extension.
func (c *client) extension(ext string) (bool, string) {
	if err := c.hello(); err != nil {
		return false, ""
	}
	if c.ext == nil {
		return false, ""
	}
	ext = strings.ToUpper(ext)
	param, ok := c.ext[ext]
	return ok, param
}

// reset is Reset.
func (c *client) reset() error {
	if err := c.hello(); err != nil {
		return err
	}
	_, _, err := c.cmd(250, "RSET")
	return err
}

// noop is Noop.
func (c *client) noop() error {
	if err := c.hello(); err != nil {
		return err
	}
	_, _, err := c.cmd(250, "NOOP")
	return err
}

// quit is Quit.
func (c *client) quit() error {
	c.hello() // ignore error; we're quitting anyhow
	_, _, err := c.cmd(221, "QUIT")
	if err != nil {
		return err
	}
	return c.Text.Close()
}

// validateLine checks to see if a line has CR or LF as per RFC 5321.
func validateLine(line string) error {
	if strings.ContainsAny(line, "\n\r") {
		return errors.New("smtp: A line must not contain CR or LF")
	}
	return nil
}

// dotEncoder is textproto's dotWriter writing into a buffer.
type dotEncoder struct {
	out   []byte
	state int
}

const (
	wstateBegin     = iota // initial state; must be zero
	wstateBeginLine        // beginning of line
	wstateCR               // wrote \r (possibly at end of line)
	wstateData             // writing data in middle of line
)

func (d *dotEncoder) write(b []byte) {
	for _, c := range b {
		switch d.state {
		case wstateBegin, wstateBeginLine:
			d.state = wstateData
			if c == '.' {
				// escape leading dot
				d.out = append(d.out, '.')
			}
			if c == '\r' {
				d.state = wstateCR
			}
			if c == '\n' {
				d.out = append(d.out, '\r')
				d.state = wstateBeginLine
			}
		case wstateData:
			if c == '\r' {
				d.state = wstateCR
			}
			if c == '\n' {
				d.out = append(d.out, '\r')
				d.state = wstateBeginLine
			}
		case wstateCR:
			d.state = wstateData
			if c == '\n' {
				d.state = wstateBeginLine
			}
		}
		d.out = append(d.out, c)
	}
}

// close ends the block and returns the encoded bytes.
func (d *dotEncoder) close() []byte {
	switch d.state {
	case wstateBeginLine:
	case wstateCR:
		d.out = append(d.out, '\n')
	default:
		d.out = append(d.out, '\r', '\n')
	}
	d.out = append(d.out, '.', '\r', '\n')
	//gbc:take
	out := d.out
	return out
}
