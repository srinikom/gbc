//go:build gbc

// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textproto

// GBC syntax (M75 T5, docs/design/0069-net-extras.md decision 2): a
// Conn owns its connection and the bytes read ahead from it. Each read
// runs reader.go's functions over a bufio.Reader that borrows the
// connection for the call, behind the bytes the calls before read
// ahead (connSource); what that bufio.Reader reads ahead is kept for
// the next call. Each write goes through a bufio.Writer flushed before
// the call returns, as Go's PrintfLine. Go's Conn embeds a Reader, a
// Writer and a Pipeline; GBC's embeds the Pipeline and has the
// Reader's and Writer's methods (not their R and W fields).

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"net"
)

// A Conn represents a textual network protocol connection.
// It consists of a [Reader] and [Writer] to manage I/O
// and a [Pipeline] to sequence concurrent requests on the connection.
// These embedded types carry methods with them;
// see the documentation of those types for details.
type Conn struct {
	Pipeline
	conn  io.ReadWriteCloser
	ahead []byte // read from conn, not yet consumed
}

// NewConn returns a new [Conn] using conn for I/O (GBC: the Conn owns
// conn).
func NewConn(conn io.ReadWriteCloser) *Conn {
	return new(Conn{conn: conn})
}

// Close closes the connection.
func (c mut[Conn]) Close() error {
	return c.conn.Close()
}

// Dial connects to the given address on the given network using
// [net.Dial] and then returns a new [Conn] for the connection.
func Dial(network, addr string) (*Conn, error) {
	c, err := net.Dial(&network, &addr)
	if err != nil {
		return nil, err
	}
	return NewConn(c), nil
}

// connSource reads the bytes read ahead first, then the connection.
type connSource[a lifetime] struct {
	s    mutex[aheadBytes]
	conn ref[io.ReadWriteCloser, a]
}

type aheadBytes struct {
	b   []byte
	off int
}

func (s ref[connSource[a]]) Read(p mutview[byte]) (int, error) {
	{
		g := s.s.Lock()
		if g.off < len(g.b) {
			n := copy(p, g.b[g.off:])
			g.off += n
			return n, nil
		}
	}
	return s.conn.Read(p)
}

// keep returns the bytes br and src hold that the call did not consume:
// the next call reads them first.
func keep[a lifetime, b lifetime](br mut[bufio.Reader[a]], src ref[connSource[b]]) []byte {
	n := br.Buffered()
	out := []byte{}
	if n > 0 {
		p, _ := br.Peek(n)
		out = append(out, p...)
	}
	g := src.s.Lock()
	out = append(out, g.b[g.off:]...)
	return out
}

// ReadLine is [Reader.ReadLine].
func (c mut[Conn]) ReadLine() (string, error) {
	src := connSource{s: mutex(aheadBytes{b: take(c.ahead)}), conn: &c.conn}
	br := bufio.NewReader(&src)
	line, err := readLineSlice(mut(br), -1)
	c.ahead = keep(mut(br), &src)
	return string(line), err
}

// ReadLineBytes is [Reader.ReadLineBytes].
func (c mut[Conn]) ReadLineBytes() ([]byte, error) {
	src := connSource{s: mutex(aheadBytes{b: take(c.ahead)}), conn: &c.conn}
	br := bufio.NewReader(&src)
	line, err := readLineSlice(mut(br), -1)
	c.ahead = keep(mut(br), &src)
	return line, err
}

// ReadContinuedLine is [Reader.ReadContinuedLine].
func (c mut[Conn]) ReadContinuedLine() (string, error) {
	src := connSource{s: mutex(aheadBytes{b: take(c.ahead)}), conn: &c.conn}
	br := bufio.NewReader(&src)
	line, err := readContinuedLineSlice(mut(br), -1, 0)
	c.ahead = keep(mut(br), &src)
	return string(line), err
}

// ReadContinuedLineBytes is [Reader.ReadContinuedLineBytes].
func (c mut[Conn]) ReadContinuedLineBytes() ([]byte, error) {
	src := connSource{s: mutex(aheadBytes{b: take(c.ahead)}), conn: &c.conn}
	br := bufio.NewReader(&src)
	line, err := readContinuedLineSlice(mut(br), -1, 0)
	c.ahead = keep(mut(br), &src)
	return line, err
}

// ReadCodeLine is [Reader.ReadCodeLine].
func (c mut[Conn]) ReadCodeLine(expectCode int) (int, string, error) {
	src := connSource{s: mutex(aheadBytes{b: take(c.ahead)}), conn: &c.conn}
	br := bufio.NewReader(&src)
	code, msg, err := readCodeLineOnly(mut(br), expectCode)
	c.ahead = keep(mut(br), &src)
	return code, msg, err
}

// ReadResponse is [Reader.ReadResponse].
func (c mut[Conn]) ReadResponse(expectCode int) (int, string, error) {
	src := connSource{s: mutex(aheadBytes{b: take(c.ahead)}), conn: &c.conn}
	br := bufio.NewReader(&src)
	code, msg, err := readResponse(mut(br), expectCode)
	c.ahead = keep(mut(br), &src)
	return code, msg, err
}

// DotReader is [Reader.DotReader] (the block is read when it is
// called).
func (c mut[Conn]) DotReader() io.Reader {
	b, err := c.ReadDotBytes()
	return newDotBytes(b, err)
}

// ReadDotBytes is [Reader.ReadDotBytes].
func (c mut[Conn]) ReadDotBytes() ([]byte, error) {
	src := connSource{s: mutex(aheadBytes{b: take(c.ahead)}), conn: &c.conn}
	br := bufio.NewReader(&src)
	b, err := readDot(mut(br))
	c.ahead = keep(mut(br), &src)
	return b, err
}

// ReadDotLines is [Reader.ReadDotLines].
func (c mut[Conn]) ReadDotLines() ([]string, error) {
	src := connSource{s: mutex(aheadBytes{b: take(c.ahead)}), conn: &c.conn}
	br := bufio.NewReader(&src)
	l, err := readDotLines(mut(br))
	c.ahead = keep(mut(br), &src)
	return l, err
}

// ReadMIMEHeader is [Reader.ReadMIMEHeader].
func (c mut[Conn]) ReadMIMEHeader() (MIMEHeader, error) {
	src := connSource{s: mutex(aheadBytes{b: take(c.ahead)}), conn: &c.conn}
	br := bufio.NewReader(&src)
	h, err := readMIMEHeader(mut(br), math.MaxInt64, math.MaxInt64)
	c.ahead = keep(mut(br), &src)
	return h, err
}

// PrintfLine is [Writer.PrintfLine].
func (c mut[Conn]) PrintfLine(format ref[string], args ...any) error {
	s := fmt.Sprintf(*format, args...)
	bw := bufio.NewWriter(&c.conn)
	bw.WriteString(&s)
	bw.WriteString(&"\r\n")
	return bw.Flush()
}

// Cmd is a convenience method that sends a command after
// waiting its turn in the pipeline. The command text is the
// result of formatting format with args and appending \r\n.
// Cmd returns the id of the command, for use with StartResponse and EndResponse.
func (c mut[Conn]) Cmd(format ref[string], args ...any) (uint, error) {
	id := c.Next()
	c.StartRequest(id)
	err := c.PrintfLine(format, args...)
	c.EndRequest(id)
	if err != nil {
		return 0, err
	}
	return id, nil
}
