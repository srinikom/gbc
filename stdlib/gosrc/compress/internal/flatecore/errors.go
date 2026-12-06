// Copyright 2026 The GBC Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package flatecore

import (
	"errors"
	"io"
)

// errWriterClosed marks a closed Compressor (flate's message).
var errWriterClosed = errors.New("flate: closed writer")

// dupErr splits a stored error into the one a call that fails again
// returns and the one kept for the next call, as Go returns its stored
// error each time. A GBC error has one owner and cannot be cloned:
// io's sentinels and the package's error types are returned as
// themselves; another error (from the stream) is returned itself and an
// error with the same message is kept.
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
	case err == errWriterClosed:
		return errWriterClosed, errWriterClosed
	}
	if e, ok := err.(CorruptInputError); ok {
		v := int64(e)
		return CorruptInputError(v), CorruptInputError(v)
	}
	if e, ok := err.(InternalError); ok {
		v := string(e)
		return InternalError(v), InternalError(v)
	}
	keep = errors.New(err.Error())
	return err, keep
}
