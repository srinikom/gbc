// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cipher

import "io"

// The Stream* objects are so simple that all their members are public. Users
// can create them themselves.

// StreamReader wraps a [Stream] into an [io.Reader]. It calls XORKeyStream
// to process each slice of data which passes through.
type StreamReader struct {
	S Stream
	R io.Reader
}

// Read reads into dst and decrypts what it read (GBC, M72: through a
// copy of the bytes read, as one buffer cannot be lent as both dst and
// src).
//
//gbc:param dst=mutview
func (r StreamReader) Read(dst []byte) (n int, err error) {
	n, err = r.R.Read(dst)
	src := make([]byte, n)
	copy(src, dst[:n])
	r.S.XORKeyStream(dst[:n], src)
	return
}

// StreamWriter wraps a [Stream] into an io.Writer. It calls XORKeyStream
// to process each slice of data which passes through. If any [StreamWriter.Write]
// call returns short then the StreamWriter is out of sync and must be discarded.
// A StreamWriter has no internal buffering; [StreamWriter.Close] does not need
// to be called to flush write data.
type StreamWriter struct {
	S   Stream
	W   io.Writer
	Err error // unused
}

func (w StreamWriter) Write(src []byte) (n int, err error) {
	c := make([]byte, len(src))
	w.S.XORKeyStream(c, src)
	n, err = w.W.Write(c)
	if n != len(src) && err == nil { // should never happen
		err = io.ErrShortWrite
	}
	return
}

// Close closes the underlying Writer and returns its Close return value, if the Writer
// is also an io.Closer. Otherwise it returns nil.
//
// GBC (M72): a pointer receiver (Go's is a value), as closing mutates the
// Writer; *StreamWriter is the io.WriteCloser.
//
//gbc:recv mut
func (w *StreamWriter) Close() error {
	return closeWriter(w.W)
}

// closeWriter closes wr if it is an io.Closer (GBC: a type switch on a
// mutable interface reference lends the closer mutable).
//
//gbc:param wr=mut
func closeWriter(wr io.Writer) error {
	switch c := wr.(type) {
	case io.Closer:
		return c.Close()
	}
	return nil
}
