// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

// GBC (M82 T3, docs/design/0081-image.md decision 4): the format table
// holds owned codec objects (Codec, codec_gbc.go: GBC only) behind a
// mutex, registered by the codecs' init functions through RegisterCodec,
// instead of Go's function values in an atomic.Value; sniff copies the
// table under the lock (Go loads a snapshot). RegisterFormat (M82 T4)
// takes static function parameters (func(static, ...): named functions
// or function literals that capture nothing, docs/design/0081-image.md
// "Amends 0013 and 0048") and registers them as a funcCodec
// (codec_gbc.go). Decode
// and DecodeConfig read through their own buffer (bufReader: Go's
// bufio.Reader, 4096 bytes), always: Go uses r itself when it has a
// Peek method, but GBC's bufio.Reader reads through a mutable receiver,
// so it is not an io.Reader, and a Peek returning a view of a reader's
// buffer cannot be called through a shared one.

import (
	"errors"
	"io"
	"sync"
)

// ErrFormat indicates that decoding encountered an unknown format.
var ErrFormat = errors.New("image: unknown format")

// A format holds an image format's name, magic header and how to decode it.
// (GBC: a codec object instead of two function values.)
type format struct {
	name, magic string
	codec       Codec
}

// formatsMu guards formats, the registered formats (GBC: Go's
// atomicFormats).
var formatsMu sync.Mutex
var formats []format

// RegisterFormat registers an image format for use by [Decode].
// Name is the name of the format, like "jpeg" or "png".
// Magic is the magic prefix that identifies the format's encoding. The magic
// string can contain "?" wildcards that each match any one byte.
// [Decode] is the function that decodes the encoded image.
// [DecodeConfig] is the function that decodes just its configuration.
//
// (GBC: decode and decodeConfig are static function values, named
// functions or function literals that capture nothing, and borrow the
// reader.)
//
//gbc:param name=own magic=own decode=func(ref)+static decodeConfig=func(ref)+static
func RegisterFormat(name, magic string, decode func(io.Reader) (Image, error), decodeConfig func(io.Reader) (Config, error)) {
	RegisterCodec(name, magic, funcCodec(decode, decodeConfig))
}

// RegisterCodec registers an image format for use by [Decode], decoded
// by c (GBC only: the standard codecs' registration, 0081 decision 4).
//
//gbc:param name=own magic=own
func RegisterCodec(name, magic string, c Codec) {
	formatsMu.Lock()
	formats = append(formats, format{name, magic, c})
	formatsMu.Unlock()
}

// match reports whether magic matches b. Magic may contain "?" wildcards.
func match(magic string, b []byte) bool {
	if len(magic) != len(b) {
		return false
	}
	for i, c := range b {
		if magic[i] != c && magic[i] != '?' {
			return false
		}
	}
	return true
}

// snapshot returns a copy of the format table (GBC: Go's sniff loads
// the atomic.Value; Decode's sniff, format_gbc.go, walks the copy
// without the lock, as the codecs' readers may block).
func snapshot() []format {
	formatsMu.Lock()
	fs := make([]format, 0, len(formats))
	for i := range formats {
		fs = append(fs, format{string([]byte(formats[i].name)), string([]byte(formats[i].magic)), clone(formats[i].codec)})
	}
	formatsMu.Unlock()
	return fs
}

// bufState is the buffer of the reader Decode and DecodeConfig read
// through (bufReader, format_gbc.go): Go's bufio.Reader (4096 bytes),
// with the stream passed to each method.
type bufState struct {
	buf  []byte
	r, w int
	err  error
}

// errNegativeRead is bufio's.
var errNegativeRead = errors.New("bufio: reader returned negative count from Read")

const bufSize = 4096

// fill reads a new chunk into the buffer (bufio.Reader.fill).
//
//gbc:param rd=ref
func (b *bufState) fill(rd io.Reader) {
	if b.buf == nil {
		b.buf = make([]byte, bufSize)
	}
	// Slide existing data to beginning.
	if b.r > 0 {
		for i := b.r; i < b.w; i++ { // GBC: copy within one slice
			b.buf[i-b.r] = b.buf[i]
		}
		b.w -= b.r
		b.r = 0
	}

	if b.w >= len(b.buf) {
		panic("bufio: tried to fill full buffer")
	}

	// Read new data: try a limited number of times.
	for i := 100; i > 0; i-- {
		n, err := rd.Read(b.buf[b.w:])
		if n < 0 {
			panic(errNegativeRead)
		}
		b.w += n
		if err != nil {
			b.err = err
			return
		}
		if n > 0 {
			return
		}
	}
	b.err = io.ErrNoProgress
}

// readErr returns the stored error once.
func (b *bufState) readErr() error {
	//gbc:take
	err := b.err
	b.err = nil
	return err
}

// peekMatch is match(magic, b) of bufio.Reader.Peek(len(magic))'s
// bytes, b, when Peek returns no error.
//
//gbc:param rd=ref
func (b *bufState) peekMatch(rd io.Reader, magic string) bool {
	n := len(magic)
	for b.w-b.r < n && b.w-b.r < bufSize && b.err == nil {
		b.fill(rd)
	}
	if n > bufSize {
		return false // ErrBufferFull
	}
	if b.w-b.r < n {
		b.readErr() // Peek returns it
		return false
	}
	return match(magic, b.buf[b.r:b.r+n])
}

// read is bufio.Reader.Read.
//
//gbc:param rd=ref
func (b *bufState) read(rd io.Reader, p []byte) (n int, err error) {
	n = len(p)
	if n == 0 {
		if b.w-b.r > 0 {
			return 0, nil
		}
		return 0, b.readErr()
	}
	if b.r == b.w {
		if b.err != nil {
			return 0, b.readErr()
		}
		if len(p) >= bufSize {
			// Large read, empty buffer.
			// Read directly into p to avoid copy.
			n, b.err = rd.Read(p)
			if n < 0 {
				panic(errNegativeRead)
			}
			return n, b.readErr()
		}
		// One read.
		// Do not use b.fill, which will loop.
		if b.buf == nil {
			b.buf = make([]byte, bufSize)
		}
		b.r = 0
		b.w = 0
		n, b.err = rd.Read(b.buf)
		if n < 0 {
			panic(errNegativeRead)
		}
		if n == 0 {
			return 0, b.readErr()
		}
		b.w += n
	}

	// copy as much as we can
	n = copy(p, b.buf[b.r:b.w])
	b.r += n
	return n, nil
}

// readByte is bufio.Reader.ReadByte.
//
//gbc:param rd=ref
func (b *bufState) readByte(rd io.Reader) (byte, error) {
	for b.r == b.w {
		if b.err != nil {
			return 0, b.readErr()
		}
		b.fill(rd) // buffer is empty
	}
	c := b.buf[b.r]
	b.r++
	return c, nil
}
