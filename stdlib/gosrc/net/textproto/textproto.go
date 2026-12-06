// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package textproto implements generic support for text-based request/response
// protocols in the style of HTTP, NNTP, and SMTP.
//
// This package enforces the HTTP/1.1 character set defined by
// RFC 9112 for header keys and values.
//
// The package provides:
//
// [Error], which represents a numeric error response from
// a server.
//
// [Pipeline], to manage pipelined requests and responses
// in a client.
//
// [Reader], to read numeric response code lines,
// key: value headers, lines wrapped with leading spaces
// on continuation lines, and whole text blocks ending
// with a dot on a line by itself.
//
// [Writer], to write dot-encoded text blocks.
//
// [Conn], a convenient packaging of [Reader], [Writer], and [Pipeline] for use
// with a single network connection.
//
// GBC (M75, docs/design/0069-net-extras.md decision 2): Go 1.26.2's
// package with these edits. Reader and Writer are GBC syntax
// (reader_gbc.go, writer_gbc.go): each owns the bufio value it is given
// (Go keeps the pointer; a GBC bufio.Reader borrows its source, and a
// struct cannot hold a reference to a borrowing struct), and their
// methods call the Go functions of reader.go and writer.go, which take
// the bufio value as a parameter. Lines are returned as owned copies
// (Go returns slices of the bufio buffer where it can). DotReader reads
// the whole dot-encoded block when it is called and returns a reader
// over the decoded bytes (an interface value cannot hold a borrow of
// the Reader); its error, if any, comes after the bytes, as Go's.
// Writer.DotWriter is not provided (its io.WriteCloser would have to
// borrow the Writer). Conn, NewConn, Dial and Cmd: M75 T5.
package textproto

import (
	"fmt"
)

// An Error represents a numeric error response from a server.
type Error struct {
	Code int
	Msg  string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%03d %s", e.Code, e.Msg)
}

// A ProtocolError describes a protocol violation such
// as an invalid response or a hung-up connection.
type ProtocolError string

func (p ProtocolError) Error() string {
	return string(p)
}

// TrimString returns s without leading and trailing ASCII space.
func TrimString(s string) string {
	for len(s) > 0 && isASCIISpace(s[0]) {
		s = s[1:]
	}
	for len(s) > 0 && isASCIISpace(s[len(s)-1]) {
		s = s[:len(s)-1]
	}
	return s
}

// TrimBytes returns b without leading and trailing ASCII space.
func TrimBytes(b []byte) []byte {
	for len(b) > 0 && isASCIISpace(b[0]) {
		b = b[1:]
	}
	for len(b) > 0 && isASCIISpace(b[len(b)-1]) {
		b = b[:len(b)-1]
	}
	return b
}

func isASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func isASCIILetter(b byte) bool {
	b |= 0x20 // make lower case
	return 'a' <= b && b <= 'z'
}
