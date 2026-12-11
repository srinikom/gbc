// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gif

// compress/lzw's decoder and encoder in LSB order (GBC, M82 T5): Go's
// gif gives lzw.NewReader its blockReader and lzw.NewWriter its
// blockWriter, which borrow the gif decoder or encoder; GBC's lzw
// Reader and Writer own their stream, so gif keeps the LZW state itself
// and passes the blockReader (with the input) or the encoder to each
// call. The code is compress/lzw's (Go 1.26.2), its error texts kept.

import (
	"errors"
	"io"
)

const (
	lzwMaxWidth           = 12
	lzwDecoderInvalidCode = 0xffff
	lzwFlushBuffer        = 1 << lzwMaxWidth
)

var (
	errLZWClosed     = errors.New("lzw: reader/writer is closed")
	errLZWOutOfCodes = errors.New("lzw: out of codes")
)

// lzwReader is compress/lzw's Reader (LSB order) reading the codes from
// a blockReader passed to each call.
type lzwReader struct {
	bits     uint32
	nBits    uint
	width    uint
	litWidth int // width in bits of literal codes
	err      error

	// The first 1<<litWidth codes are literal codes.
	// The next two codes mean clear and EOF.
	// Other valid codes are in the range [lo, hi] where lo := clear + 2,
	// with the upper bound incrementing on each code seen.
	//
	// overflow is the code at which hi overflows the code width. It always
	// equals 1 << width.
	//
	// last is the most recently seen code, or decoderInvalidCode.
	//
	// An invariant is that hi < overflow.
	clear, eof, hi, overflow, last uint16

	// Each code c in [lo, hi] expands to two or more bytes. For c != hi:
	//   suffix[c] is the last of these bytes.
	//   prefix[c] is the code for all but the last byte.
	//   This code can either be a literal code or another code in [lo, c).
	// The c == hi case is a special case.
	suffix [1 << lzwMaxWidth]uint8
	prefix [1 << lzwMaxWidth]uint16

	// output is the temporary output buffer.
	// Literal codes are accumulated from the start of the buffer.
	// Non-literal codes decode to a sequence of suffixes that are first
	// written right-to-left from the end of the buffer before being copied
	// to the start of the buffer.
	// It is flushed when it contains >= 1<<maxWidth bytes,
	// so that there is always room to decode an entire code.
	output [2 * 1 << lzwMaxWidth]byte
	o      int // write index into output
	// bytes to return from Read: output[toReadLo:toReadHi]
	toReadLo, toReadHi int
}

// newLZWReader is lzw.NewReader(br, lzw.LSB, litWidth) (2 <= litWidth
// <= 8, checked by the caller).
func newLZWReader(litWidth int) *lzwReader {
	r := &lzwReader{}
	r.litWidth = litWidth
	r.width = 1 + uint(litWidth)
	r.clear = uint16(1) << uint(litWidth)
	r.eof, r.hi = r.clear+1, r.clear+1
	r.overflow = uint16(1) << r.width
	r.last = lzwDecoderInvalidCode
	return r
}

// readLSB returns the next code for "Least Significant Bits first" data.
//
//gbc:param r0=ref
func (r *lzwReader) readLSB(br *blockReader, r0 io.Reader, in *input) (uint16, error) {
	for r.nBits < r.width {
		x, err := br.readByte(r0, in)
		if err != nil {
			return 0, err
		}
		r.bits |= uint32(x) << r.nBits
		r.nBits += 8
	}
	code := uint16(r.bits & (1<<r.width - 1))
	r.bits >>= r.width
	r.nBits -= r.width
	return code, nil
}

// read is Reader.Read.
//
//gbc:param r0=ref
func (r *lzwReader) read(br *blockReader, r0 io.Reader, in *input, b []byte) (int, error) {
	for {
		if r.toReadLo < r.toReadHi {
			n := copy(b, r.output[r.toReadLo:r.toReadHi])
			r.toReadLo += n
			return n, nil
		}
		if r.err != nil {
			return 0, r.stickyErr()
		}
		r.decode(br, r0, in)
	}
}

// readFull is Go's readFull(lzwr, b) (io.ReadFull; io.EOF becomes
// io.ErrUnexpectedEOF).
//
//gbc:param r0=ref
func (r *lzwReader) readFull(br *blockReader, r0 io.Reader, in *input, b []byte) error {
	n := 0
	var err error
	for n < len(b) && err == nil {
		var nn int
		nn, err = r.read(br, r0, in, b[n:])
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

// decode decompresses bytes from r and leaves them in d.toRead.
//
//gbc:param r0=ref
func (r *lzwReader) decode(br *blockReader, r0 io.Reader, in *input) {
	// Loop over the code stream, converting codes into decompressed bytes.
loop:
	for {
		code, err := r.readLSB(br, r0, in)
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			r.err = err
			break
		}
		switch {
		case code < r.clear:
			// We have a literal code.
			r.output[r.o] = uint8(code)
			r.o++
			if r.last != lzwDecoderInvalidCode {
				// Save what the hi code expands to.
				r.suffix[r.hi] = uint8(code)
				r.prefix[r.hi] = r.last
			}
		case code == r.clear:
			r.width = 1 + uint(r.litWidth)
			r.hi = r.eof
			r.overflow = 1 << r.width
			r.last = lzwDecoderInvalidCode
			continue
		case code == r.eof:
			r.err = io.EOF
			break loop
		case code <= r.hi:
			c, i := code, len(r.output)-1
			if code == r.hi && r.last != lzwDecoderInvalidCode {
				// code == hi is a special case which expands to the last expansion
				// followed by the head of the last expansion. To find the head, we walk
				// the prefix chain until we find a literal code.
				c = r.last
				for c >= r.clear {
					c = r.prefix[c]
				}
				r.output[i] = uint8(c)
				i--
				c = r.last
			}
			// Copy the suffix chain into output and then write that to w.
			for c >= r.clear {
				r.output[i] = r.suffix[c]
				i--
				c = r.prefix[c]
			}
			r.output[i] = uint8(c)
			// copy(r.output[r.o:], r.output[i:]): GBC's copy takes no two
			// borrows of one array
			for j := i; j < len(r.output) && r.o < len(r.output); j++ {
				r.output[r.o] = r.output[j]
				r.o++
			}
			if r.last != lzwDecoderInvalidCode {
				// Save what the hi code expands to.
				r.suffix[r.hi] = uint8(c)
				r.prefix[r.hi] = r.last
			}
		default:
			r.err = errors.New("lzw: invalid code")
			break loop
		}
		r.last, r.hi = code, r.hi+1
		if r.hi >= r.overflow {
			if r.hi > r.overflow {
				panic("unreachable")
			}
			if r.width == lzwMaxWidth {
				r.last = lzwDecoderInvalidCode
				// Undo the d.hi++ a few lines above, so that (1) we maintain
				// the invariant that d.hi < d.overflow, and (2) d.hi does not
				// eventually overflow a uint16.
				r.hi--
			} else {
				r.width++
				r.overflow = 1 << r.width
			}
		}
		if r.o >= lzwFlushBuffer {
			break
		}
	}
	// Flush pending output.
	r.toReadLo, r.toReadHi = 0, r.o
	r.o = 0
}

// stickyErr returns r.err again (dupErr).
func (r *lzwReader) stickyErr() error {
	//gbc:take
	err, keep := dupErr(r.err)
	r.err = keep
	return err
}

const (
	// A code is a 12 bit value, stored as a uint32 when encoding to avoid
	// type conversions when shifting bits.
	lzwMaxCode     = 1<<12 - 1
	lzwInvalidCode = 1<<32 - 1
	// There are 1<<12 possible codes, which is an upper bound on the number of
	// valid hash table entries at any given point in time. tableSize is 4x that.
	lzwTableSize = 4 * 1 << 12
	lzwTableMask = lzwTableSize - 1
	// A hash table entry is a uint32. Zero is an invalid entry since the
	// lower 12 bits of a valid entry must be a non-literal code.
	lzwInvalidEntry = 0
)

// lzwWriter is compress/lzw's Writer (LSB order) writing the compressed
// bytes to the encoder's blockWriter (Go's blockWriter.WriteByte), which
// is passed to each call.
type lzwWriter struct {
	// litWidth is the width in bits of literal codes.
	litWidth uint
	// nBits, width and bits are the state for converting a code stream
	// into a byte stream.
	nBits uint
	width uint
	bits  uint32
	// hi is the code implied by the next code emission.
	// overflow is the code at which hi overflows the code width.
	hi, overflow uint32
	// savedCode is the accumulated code at the end of the most recent Write
	// call. It is equal to invalidCode if there was no such call.
	savedCode uint32
	// err is the first error encountered during writing. Closing the writer
	// will make any future Write calls return errClosed
	err error
	// table is the hash table from 20-bit keys to 12-bit values. Each table
	// entry contains key<<12|val and collisions resolve by linear probing.
	// The keys consist of a 12-bit code prefix and an 8-bit byte suffix.
	// The values are a 12-bit code.
	table [lzwTableSize]uint32
}

// newLZWWriter is lzw.NewWriter(bw, lzw.LSB, litWidth) (2 <= litWidth
// <= 8).
func newLZWWriter(litWidth int) *lzwWriter {
	w := &lzwWriter{}
	lw := uint(litWidth)
	w.width = 1 + lw
	w.litWidth = lw
	w.hi = 1<<lw + 1
	w.overflow = 1 << (lw + 1)
	w.savedCode = lzwInvalidCode
	return w
}

// write writes the code c for "Least Significant Bits first" data.
func (w *lzwWriter) write(e *encoder, c uint32) error {
	w.bits |= c << w.nBits
	w.nBits += w.width
	for w.nBits >= 8 {
		if err := e.blockWriteByte(uint8(w.bits)); err != nil {
			return err
		}
		w.bits >>= 8
		w.nBits -= 8
	}
	return nil
}

// incHi increments e.hi and checks for both overflow and running out of
// unused codes. In the latter case, incHi sends a clear code, resets the
// writer state and returns errOutOfCodes.
func (w *lzwWriter) incHi(e *encoder) error {
	w.hi++
	if w.hi == w.overflow {
		w.width++
		w.overflow <<= 1
	}
	if w.hi == lzwMaxCode {
		clear := uint32(1) << w.litWidth
		if err := w.write(e, clear); err != nil {
			return err
		}
		w.width = w.litWidth + 1
		w.hi = clear + 1
		w.overflow = clear << 1
		for i := range w.table {
			w.table[i] = lzwInvalidEntry
		}
		return errLZWOutOfCodes
	}
	return nil
}

// Write writes a compressed representation of p to the encoder.
func (w *lzwWriter) Write(e *encoder, p []byte) (n int, err error) {
	if w.err != nil {
		return 0, w.stickyErr()
	}
	if len(p) == 0 {
		return 0, nil
	}
	if maxLit := uint8(1<<w.litWidth - 1); maxLit != 0xff {
		for _, x := range p {
			if x > maxLit {
				w.err = errors.New("lzw: input byte too large for the litWidth")
				return 0, w.stickyErr()
			}
		}
	}
	n = len(p)
	code := w.savedCode
	if code == lzwInvalidCode {
		// This is the first write; send a clear code.
		// https://www.w3.org/Graphics/GIF/spec-gif89a.txt Appendix F
		// "Variable-Length-Code LZW Compression" says that "Encoders should
		// output a Clear code as the first code of each image data stream".
		//
		// LZW compression isn't only used by GIF, but it's cheap to follow
		// that directive unconditionally.
		clear := uint32(1) << w.litWidth
		if err := w.write(e, clear); err != nil {
			return 0, err
		}
		// After the starting clear code, the next code sent (for non-empty
		// input) is always a literal code.
		code, p = uint32(p[0]), p[1:]
	}
loop:
	for _, x := range p {
		literal := uint32(x)
		key := code<<8 | literal
		// If there is a hash table hit for this key then we continue the loop
		// and do not emit a code yet.
		hash := (key>>12 ^ key) & lzwTableMask
		for h, t := hash, w.table[hash]; t != lzwInvalidEntry; {
			if key == t>>12 {
				code = t & lzwMaxCode
				continue loop
			}
			h = (h + 1) & lzwTableMask
			t = w.table[h]
		}
		// Otherwise, write the current code, and literal becomes the start of
		// the next emitted code.
		if w.err = w.write(e, code); w.err != nil {
			return 0, w.stickyErr()
		}
		code = literal
		// Increment e.hi, the next implied code. If we run out of codes, reset
		// the encoder state (including clearing the hash table) and continue.
		if err1 := w.incHi(e); err1 != nil {
			if err1 == errLZWOutOfCodes {
				continue
			}
			w.err = err1
			return 0, w.stickyErr()
		}
		// Otherwise, insert key -> e.hi into the map that e.table represents.
		for {
			if w.table[hash] == lzwInvalidEntry {
				w.table[hash] = (key << 12) | w.hi
				break
			}
			hash = (hash + 1) & lzwTableMask
		}
	}
	w.savedCode = code
	return n, nil
}

// Close closes the writer, flushing any pending output (Go: to the
// blockWriter, whose Flush returns the encoder's error).
func (w *lzwWriter) Close(e *encoder) error {
	if w.err != nil {
		if w.err == errLZWClosed {
			return nil
		}
		return w.stickyErr()
	}
	// Make any future calls to Write return errClosed.
	w.err = errLZWClosed
	// Write the savedCode if valid.
	if w.savedCode != lzwInvalidCode {
		savedCode := w.savedCode
		if err := w.write(e, savedCode); err != nil {
			return err
		}
		if err := w.incHi(e); err != nil && err != errLZWOutOfCodes {
			return err
		}
	} else {
		// Write the starting clear code, as w.Write did not.
		clear := uint32(1) << w.litWidth
		if err := w.write(e, clear); err != nil {
			return err
		}
	}
	// Write the eof code.
	eof := uint32(1)<<w.litWidth + 1
	if err := w.write(e, eof); err != nil {
		return err
	}
	// Write the final bits.
	if w.nBits > 0 {
		if err := e.blockWriteByte(uint8(w.bits)); err != nil {
			return err
		}
	}
	return e.s.errCopy() // Go's blockWriter.Flush
}

// stickyErr returns w.err again (dupErr).
func (w *lzwWriter) stickyErr() error {
	//gbc:take
	err, keep := dupErr(w.err)
	w.err = keep
	return err
}
