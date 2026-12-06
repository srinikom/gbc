// Copyright 2026 The GBC Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lzw

import (
	"errors"
	"io"
)

// dupErr splits a stored error into the one a Read or Write that fails
// again returns and the one kept for the next call, as Go returns its
// stored error each time (GBC, M71). A GBC error has one owner and
// cannot be cloned: io's and the package's sentinels are returned as
// themselves (a copy with their identity); another error is returned
// itself and an error with the same message is kept.
func dupErr(err error) (ret, keep error) {
	switch {
	case err == nil:
		return nil, nil
	case err == io.EOF:
		return io.EOF, io.EOF
	case err == io.ErrUnexpectedEOF:
		return io.ErrUnexpectedEOF, io.ErrUnexpectedEOF
	case err == errClosed:
		return errClosed, errClosed
	case err == errOutOfCodes:
		return errOutOfCodes, errOutOfCodes
	}
	keep = errors.New(err.Error())
	return err, keep
}

// stickyErr returns b.err again (dupErr).
func (b *outBuf) stickyErr() error {
	//gbc:take
	err, keep := dupErr(b.err)
	b.err = keep
	return err
}

// stickyErr returns w.err again (dupErr).
func (w *encoder) stickyErr() error {
	//gbc:take
	err, keep := dupErr(w.err)
	w.err = keep
	return err
}

// stickyErr returns r.err again (dupErr).
func (r *decoder) stickyErr() error {
	//gbc:take
	err, keep := dupErr(r.err)
	r.err = keep
	return err
}
