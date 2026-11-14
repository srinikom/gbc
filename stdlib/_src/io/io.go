// Package io: GBC standard library (docs/design/0015-stdlib-io.md).
//
// Readers fill a mutable view; writers read a shared view. Wrappers
// (bufio) hold a borrow of the stream they wrap.
package io

import "errors"

// Reader reads up to len(p) bytes into p. At end of input it returns
// 0, EOF.
type Reader interface {
	Read(p mutview[byte]) (int, error)
}

// Writer writes p, returning the number of bytes written and an error
// when that is less than len(p).
type Writer interface {
	Write(p view[byte]) (int, error)
}

// EOF is returned by Read when no more input is available.
var EOF = errors.New("EOF")

// ErrUnexpectedEOF means that EOF was encountered in the middle of
// reading a fixed-size block or data structure.
var ErrUnexpectedEOF = errors.New("unexpected EOF")

// ErrShortWrite means that a write accepted fewer bytes than requested
// but failed to return an explicit error.
var ErrShortWrite = errors.New("short write")

// ErrNoProgress is returned by some clients of a Reader when many calls
// to Read have failed to return any data or error.
var ErrNoProgress = errors.New("multiple Read calls return no data or error")

// ReadAll reads from r until an error or EOF and returns the data it
// read. A successful call returns err == nil, not EOF.
func ReadAll(r ref[Reader]) ([]byte, error) {
	var b []byte
	var chunk [4096]byte
	empties := 0
	for {
		n, err := r.Read(mut(chunk[:]))
		if n > 0 {
			b = append(b, chunk[:n]...)
			empties = 0
		}
		if err != nil {
			if err == EOF {
				return b, nil
			}
			return b, err
		}
		if n == 0 {
			empties++
			if empties > 100 {
				return b, ErrNoProgress
			}
		}
	}
}
