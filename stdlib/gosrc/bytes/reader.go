package bytes

// Adapted from Go's bytes/reader.go (Copyright 2012 The Go Authors; BSD
// license). The Reader owns a copy of its data.

import (
	"errors"
	"io"
	"sync"
	"unicode/utf8"
)

// A Reader implements reading from a byte slice. Unlike a Buffer, a
// Reader is read-only and supports seeking. The zero value operates
// like a Reader of an empty slice. Its position is behind a mutex, as a
// Buffer's state is (io.Reader takes a shared receiver in GBC).
type Reader struct {
	mu sync.Mutex //gbc:guards r
	r  reader
}

// reader is a Reader's state.
type reader struct {
	s        []byte
	i        int64 // current reading index
	prevRune int   // index of previous rune; or < 0
}

// Len returns the number of bytes of the unread portion of the slice.
func (r *reader) Len() int {
	if r.i >= int64(len(r.s)) {
		return 0
	}
	return int(int64(len(r.s)) - r.i)
}

// Size returns the original length of the underlying byte slice.
func (r *reader) Size() int64 { return int64(len(r.s)) }

// Read implements the io.Reader interface.
func (r *reader) Read(b []byte) (n int, err error) {
	if r.i >= int64(len(r.s)) {
		return 0, io.EOF
	}
	r.prevRune = -1
	n = copy(b, r.s[r.i:])
	r.i += int64(n)
	return n, nil
}

// ReadAt reads len(b) bytes at offset off.
func (r *reader) ReadAt(b []byte, off int64) (n int, err error) {
	if off < 0 {
		return 0, errors.New("bytes.Reader.ReadAt: negative offset")
	}
	if off >= int64(len(r.s)) {
		return 0, io.EOF
	}
	n = copy(b, r.s[off:])
	if n < len(b) {
		err = io.EOF
	}
	return n, err
}

// ReadByte implements the io.ByteReader interface.
func (r *reader) ReadByte() (byte, error) {
	r.prevRune = -1
	if r.i >= int64(len(r.s)) {
		return 0, io.EOF
	}
	b := r.s[r.i]
	r.i++
	return b, nil
}

// UnreadByte complements ReadByte in implementing the io.ByteScanner
// interface.
func (r *reader) UnreadByte() error {
	if r.i <= 0 {
		return errors.New("bytes.Reader.UnreadByte: at beginning of slice")
	}
	r.prevRune = -1
	r.i--
	return nil
}

// ReadRune implements the io.RuneReader interface.
func (r *reader) ReadRune() (ch rune, size int, err error) {
	if r.i >= int64(len(r.s)) {
		r.prevRune = -1
		return 0, 0, io.EOF
	}
	r.prevRune = int(r.i)
	if c := r.s[r.i]; c < utf8.RuneSelf {
		r.i++
		return rune(c), 1, nil
	}
	ch, size = utf8.DecodeRune(r.s[r.i:])
	r.i += int64(size)
	return ch, size, nil
}

// UnreadRune complements ReadRune in implementing the io.RuneScanner
// interface.
func (r *reader) UnreadRune() error {
	if r.i <= 0 {
		return errors.New("bytes.Reader.UnreadRune: at beginning of slice")
	}
	if r.prevRune < 0 {
		return errors.New("bytes.Reader.UnreadRune: previous operation was not ReadRune")
	}
	r.i = int64(r.prevRune)
	r.prevRune = -1
	return nil
}

// Seek implements the io.Seeker interface.
func (r *reader) Seek(offset int64, whence int) (int64, error) {
	r.prevRune = -1
	var abs int64
	switch whence {
	case io.SeekStart:
		abs = offset
	case io.SeekCurrent:
		abs = r.i + offset
	case io.SeekEnd:
		abs = int64(len(r.s)) + offset
	default:
		return 0, errors.New("bytes.Reader.Seek: invalid whence")
	}
	if abs < 0 {
		return 0, errors.New("bytes.Reader.Seek: negative position")
	}
	r.i = abs
	return abs, nil
}

// Reset resets the Reader to be reading from a copy of b.
func (r *reader) Reset(b []byte) {
	r.s = append([]byte(nil), b...)
	r.i = 0
	r.prevRune = -1
}

// NewReader returns a new Reader reading from a copy of b.
func NewReader(b []byte) *Reader {
	s := append([]byte(nil), b...)
	return &Reader{r: reader{s, 0, -1}}
}

// The methods of Reader lock its state and call reader's.

// Len returns the number of bytes of the unread portion of the slice.
func (r *Reader) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.Len()
}

// Size returns the original length of the underlying byte slice.
func (r *Reader) Size() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.Size()
}

// Read implements the io.Reader interface.
func (r *Reader) Read(b []byte) (n int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.Read(b)
}

// ReadAt reads len(b) bytes at offset off.
func (r *Reader) ReadAt(b []byte, off int64) (n int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.ReadAt(b, off)
}

// ReadByte reads and returns the next byte, or io.EOF.
func (r *Reader) ReadByte() (byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.ReadByte()
}

// UnreadByte complements ReadByte.
func (r *Reader) UnreadByte() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.UnreadByte()
}

// ReadRune reads and returns the next UTF-8-encoded code point.
func (r *Reader) ReadRune() (ch rune, size int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.ReadRune()
}

// UnreadRune complements ReadRune.
func (r *Reader) UnreadRune() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.UnreadRune()
}

// Seek implements the io.Seeker interface.
func (r *Reader) Seek(offset int64, whence int) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.Seek(offset, whence)
}

// Reset resets the Reader to be reading from a copy of b.
func (r *Reader) Reset(b []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.r.Reset(b)
}
