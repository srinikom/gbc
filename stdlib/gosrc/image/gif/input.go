// Copyright 2026 The GBC Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gif

import (
	"errors"
	"io"
)

// input reads the decoder's reader r, which is passed to each call
// (GBC, M82 T5): Go's decode reads a reader that has ReadByte directly
// and wraps another in a bufio.Reader of 4096 bytes; input does the
// same.
type input struct {
	direct bool // r has ReadByte: read it directly, as Go does

	// Go's bufio.Reader (when !direct): buf[lo:hi] is buffered
	buf    [4096]byte
	lo, hi int
	err    error
}

// newInput returns an input reading r.
//
//gbc:param r=ref
func newInput(r io.Reader) input {
	_, direct := r.(io.ByteReader)
	return input{direct: direct}
}

// readByte is Go's readByte(d.r): io.EOF becomes io.ErrUnexpectedEOF.
//
//gbc:param r=ref
func (in *input) readByte(r io.Reader) (byte, error) {
	b, err := in.readByte1(r)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return b, err
}

// readFull is Go's readFull(d.r, b): io.ReadFull, with io.EOF becoming
// io.ErrUnexpectedEOF.
//
//gbc:param r=ref
func (in *input) readFull(r io.Reader, b []byte) error {
	n := 0
	var err error
	for n < len(b) && err == nil {
		var nn int
		nn, err = in.read(r, b[n:])
		n += nn
	}
	if n >= len(b) {
		err = nil
	} else if n > 0 && err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return err
}

// readByte1 is the reader's ReadByte, or bufio.Reader.ReadByte.
//
//gbc:param r=ref
func (in *input) readByte1(r io.Reader) (byte, error) {
	if in.direct {
		// GBC: Go calls the reader's ReadByte; a Read of one byte
		// consumes the same (io.ByteReader's ReadByte mutates its
		// receiver, which is lent shared).
		var one [1]byte
		for i := 100; i > 0; i-- {
			n, err := r.Read(one[:])
			if n > 0 {
				return one[0], nil
			}
			if err != nil {
				return 0, err
			}
		}
		return 0, io.ErrNoProgress
	}
	for in.lo == in.hi {
		if in.err != nil {
			return 0, in.readErr()
		}
		in.fill(r)
	}
	c := in.buf[in.lo]
	in.lo++
	return c, nil
}

// read is the reader's Read, or bufio.Reader.Read.
//
//gbc:param r=ref
func (in *input) read(r io.Reader, p []byte) (int, error) {
	if in.direct {
		return r.Read(p)
	}
	n := len(p)
	if n == 0 {
		if in.lo < in.hi {
			return 0, nil
		}
		return 0, in.readErr()
	}
	if in.lo == in.hi {
		if in.err != nil {
			return 0, in.readErr()
		}
		if len(p) >= len(in.buf) {
			// Large read, empty buffer: read directly into p.
			n, in.err = r.Read(p)
			if n < 0 {
				panic(errNegativeRead)
			}
			return n, in.readErr()
		}
		in.lo, in.hi = 0, 0
		n, in.err = r.Read(in.buf[:])
		if n < 0 {
			panic(errNegativeRead)
		}
		if n == 0 {
			return 0, in.readErr()
		}
		in.hi += n
	}
	n = copy(p, in.buf[in.lo:in.hi])
	in.lo += n
	return n, nil
}

// fill is bufio.Reader.fill on an empty buffer.
//
//gbc:param r=ref
func (in *input) fill(r io.Reader) {
	in.lo, in.hi = 0, 0
	for i := 100; i > 0; i-- {
		n, err := r.Read(in.buf[:])
		if n < 0 || n > len(in.buf) {
			panic(errNegativeRead)
		}
		in.hi = n
		if err != nil {
			in.err = err
			return
		}
		if n > 0 {
			return
		}
	}
	in.err = io.ErrNoProgress
}

// readErr returns the stored error once (bufio.Reader.readErr).
func (in *input) readErr() error {
	//gbc:take
	err := in.err
	in.err = nil
	return err
}

var errNegativeRead = errors.New("bufio: reader returned negative count from Read")

// dupErr splits a stored error into the one a call that fails again
// returns and the one kept for the next call, as Go returns its stored
// error each time (GBC: an error has one owner): io's and the package's
// sentinels are returned as themselves; another error is returned
// itself and an error with the same message is kept.
func dupErr(err error) (ret, keep error) {
	switch {
	case err == nil:
		return nil, nil
	case err == io.EOF:
		return io.EOF, io.EOF
	case err == io.ErrUnexpectedEOF:
		return io.ErrUnexpectedEOF, io.ErrUnexpectedEOF
	case err == io.ErrNoProgress:
		return io.ErrNoProgress, io.ErrNoProgress
	case err == io.ErrShortWrite:
		return io.ErrShortWrite, io.ErrShortWrite
	case err == errTooMuch:
		return errTooMuch, errTooMuch
	case err == errLZWClosed:
		return errLZWClosed, errLZWClosed
	case err == errLZWOutOfCodes:
		return errLZWOutOfCodes, errLZWOutOfCodes
	}
	keep = errors.New(err.Error())
	return err, keep
}

// stickyErr returns b.err again (dupErr).
func (b *blockReader) stickyErr() error {
	//gbc:take
	err, keep := dupErr(b.err)
	b.err = keep
	return err
}
