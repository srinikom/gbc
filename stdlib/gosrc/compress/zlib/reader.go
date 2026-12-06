// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

/*
Package zlib implements reading and writing of zlib format compressed data,
as specified in RFC 1950.

The implementation provides filters that uncompress during reading
and compress during writing.  For example, to write compressed data
to a buffer:

	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	w.Write([]byte("hello, world\n"))
	w.Close()

and to read that data back:

	r, err := zlib.NewReader(&b)
	io.Copy(os.Stdout, r)
	r.Close()

GBC standard library (M71): Go 1.26.2's source, lowered by go run
./stdlib/lower. Edits: NewReader and NewReaderDict return interfaces,
which cannot hold a borrow in GBC, so the reader owns its stream (pass
bytes.NewReader(b), not &b); NewWriter returns a pointer in Go, so the
Writer borrows its writer, as bufio.Writer does, and is declared in GBC
syntax (writer_gbc.go; no Go file refers to it). Both keep their state
behind a mutex, so Read and Write take a shared receiver
(docs/design/0015-stdlib-io.md, amendment of 2026-12-05). The DEFLATE
decompressor and compressor are compress/internal/flatecore's, over the
reader's own input buffer (Go's bufio.Reader: one byte per Read when the
stream is an io.ByteReader, else 4096-byte reads); the compressor's
bytes are written to the stream after each call (Go's bytes; the number
of underlying Write calls may differ). Stored errors returned again go
through dupErr (a GBC error has one owner); fmt.Errorf is a
concatenation. A dictionary is present when it is not empty (a GBC view
is never nil: Go's NewWriterLevelDict with an empty non-nil dictionary
writes the FDICT flag). NewWriterLevel and NewWriterLevelDict with an
invalid level return a Writer that fails every call with the error (Go:
nil).
*/
package zlib

import (
	"compress/flate"
	"encoding/binary"
	"errors"
	"gbc/stdlib/gosrc/compress/internal/flatecore"
	"hash"
	"hash/adler32"
	"io"
	"sync"
)

const (
	zlibDeflate   = 8
	zlibMaxWindow = 7
)

var (
	// ErrChecksum is returned when reading ZLIB data that has an invalid checksum.
	ErrChecksum = errors.New("zlib: invalid checksum")
	// ErrDictionary is returned when reading ZLIB data that has an invalid dictionary.
	ErrDictionary = errors.New("zlib: invalid dictionary")
	// ErrHeader is returned when reading ZLIB data that has an invalid header.
	ErrHeader = errors.New("zlib: invalid header")
)

// reader is the ReadCloser NewReader returns: its state behind a mutex.
type reader struct {
	mu sync.Mutex //gbc:guards s
	s  readState
}

// readState is Go's reader: the stream it owns, Go's bufio.Reader over
// it (in) and the decompressor.
type readState struct {
	src     io.Reader
	in      flatecore.Input
	d       flatecore.Decompressor
	digest  hash.Hash32
	err     error
	scratch [4]byte
}

// Resetter resets a ReadCloser returned by [NewReader] or [NewReaderDict]
// to switch to a new underlying Reader. This permits reusing a ReadCloser
// instead of allocating a new one.
type Resetter interface {
	// Reset discards any buffered data and resets the Resetter as if it was
	// newly initialized with the given reader.
	Reset(r io.Reader, dict []byte) error
}

// NewReader creates a new ReadCloser.
// Reads from the returned ReadCloser read and decompress data from r.
// If r does not implement [io.ByteReader], the decompressor may read more
// data than necessary from r.
// It is the caller's responsibility to call Close on the ReadCloser when done.
//
// The [io.ReadCloser] returned by NewReader also implements [Resetter].
func NewReader(r io.Reader) (io.ReadCloser, error) {
	return NewReaderDict(r, []byte{}) // (GBC: a view is never nil)
}

// NewReaderDict is like [NewReader] but uses a preset dictionary.
// NewReaderDict ignores the dictionary if the compressed data does not refer to it.
// If the compressed data refers to a different dictionary, NewReaderDict returns [ErrDictionary].
//
// The ReadCloser returned by NewReaderDict also implements [Resetter].
func NewReaderDict(r io.Reader, dict []byte) (io.ReadCloser, error) {
	z := new(reader)
	err := z.Reset(r, dict)
	if err != nil {
		return nil, err
	}
	return z, nil
}

func (z *reader) Read(p []byte) (int, error) {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.s.read(p)
}

func (z *readState) read(p []byte) (int, error) {
	if z.err != nil {
		return 0, z.stickyErr()
	}

	var n int
	var derr error
	n, derr = z.d.Read(&z.in, z.src, p)
	z.err = convErr(derr)
	z.digest.Write(p[0:n])
	if z.err != io.EOF {
		// In the normal case we return here.
		return n, z.stickyErr()
	}

	// Finished file; check checksum.
	if _, err := z.in.ReadFull(z.src, z.scratch[0:4]); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		z.err = err
		return n, z.stickyErr()
	}
	// ZLIB (RFC 1950) is big-endian, unlike GZIP (RFC 1952).
	checksum := binary.BigEndian.Uint32(z.scratch[:4])
	if checksum != z.digest.Sum32() {
		z.err = ErrChecksum
		return n, z.stickyErr()
	}
	return n, io.EOF
}

// Calling Close does not close the wrapped [io.Reader] originally passed to [NewReader].
// In order for the ZLIB checksum to be verified, the reader must be
// fully consumed until the [io.EOF].
func (z *reader) Close() error {
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.s.err != nil && z.s.err != io.EOF {
		return z.s.stickyErr()
	}
	z.s.err = convErr(z.s.d.Close())
	return z.s.stickyErr()
}

func (z *reader) Reset(r io.Reader, dict []byte) error {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.s.reset(r, dict)
}

//gbc:param dict=view
func (z *readState) reset(r io.Reader, dict []byte) error {
	z.err = nil
	z.scratch = [4]byte{}
	z.in.Reset(r)
	z.src = r

	// Read the header (RFC 1950 section 2.2.).
	_, z.err = z.in.ReadFull(z.src, z.scratch[0:2])
	if z.err != nil {
		if z.err == io.EOF {
			z.err = io.ErrUnexpectedEOF
		}
		return z.stickyErr()
	}
	h := binary.BigEndian.Uint16(z.scratch[:2])
	if (z.scratch[0]&0x0f != zlibDeflate) || (z.scratch[0]>>4 > zlibMaxWindow) || (h%31 != 0) {
		z.err = ErrHeader
		return z.stickyErr()
	}
	haveDict := z.scratch[1]&0x20 != 0
	if haveDict {
		_, z.err = z.in.ReadFull(z.src, z.scratch[0:4])
		if z.err != nil {
			if z.err == io.EOF {
				z.err = io.ErrUnexpectedEOF
			}
			return z.stickyErr()
		}
		checksum := binary.BigEndian.Uint32(z.scratch[:4])
		if checksum != adler32.Checksum(dict) {
			z.err = ErrDictionary
			return z.stickyErr()
		}
	}

	// Go: flate.NewReaderDict(z.r, dict), flate.NewReader(z.r) or the
	// Resetter's Reset(z.r, dict) (which keeps the dictionary even when
	// the stream does not refer to it).
	if haveDict || z.digest != nil {
		z.d.Reset(dict)
	} else {
		z.d.Reset([]byte{})
	}
	z.digest = adler32.New()
	return nil
}

// stickyErr returns z.err again (dupErr).
func (z *readState) stickyErr() error {
	//gbc:take
	err, keep := dupErr(z.err)
	z.err = keep
	return err
}

// convErr gives flatecore's errors flate's types.
func convErr(err error) error {
	if e, ok := err.(flatecore.CorruptInputError); ok {
		v := int64(e)
		return flate.CorruptInputError(v)
	}
	if e, ok := err.(flatecore.InternalError); ok {
		v := string(e)
		return flate.InternalError(v)
	}
	return err
}

// dupErr splits a stored error into the one a call that fails again
// returns and the one kept for the next call, as Go returns its stored
// error each time (GBC: an error has one owner). Sentinels and flate's
// error types are returned as themselves; another error (from the
// stream) is returned itself and an error with its message is kept.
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
	case err == ErrChecksum:
		return ErrChecksum, ErrChecksum
	case err == ErrDictionary:
		return ErrDictionary, ErrDictionary
	case err == ErrHeader:
		return ErrHeader, ErrHeader
	}
	if e, ok := err.(flate.CorruptInputError); ok {
		v := int64(e)
		return flate.CorruptInputError(v), flate.CorruptInputError(v)
	}
	if e, ok := err.(flate.InternalError); ok {
		v := string(e)
		return flate.InternalError(v), flate.InternalError(v)
	}
	keep = errors.New(err.Error())
	return err, keep
}
