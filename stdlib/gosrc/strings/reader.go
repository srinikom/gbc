package strings

// Adapted from Go's strings/reader.go (Copyright 2009 The Go Authors;
// BSD license), M41 T7. The Reader owns its string; its position is
// behind a mutex, as bytes.Reader's is (io.Reader takes a shared
// receiver in GBC).

import (
	"errors"
	"io"
	"sync"
	"unicode/utf8"
)

// A Reader implements the io.Reader, io.ReaderAt, io.ByteReader,
// io.ByteScanner, io.RuneReader, io.RuneScanner and io.Seeker
// interfaces by reading from a string. The zero value for Reader
// operates like a Reader of an empty string.
type Reader struct {
	mu sync.Mutex //gbc:guards r
	r  reader
}

// reader is a Reader's state.
type reader struct {
	s        string
	i        int64 // current reading index
	prevRune int   // index of previous rune; or < 0
}

func (r *reader) Len() int {
	if r.i >= int64(len(r.s)) {
		return 0
	}
	return int(int64(len(r.s)) - r.i)
}

func (r *reader) Read(b []byte) (n int, err error) {
	if r.i >= int64(len(r.s)) {
		return 0, io.EOF
	}
	r.prevRune = -1
	n = copyAt(b, r.s, int(r.i))
	r.i += int64(n)
	return n, nil
}

// copyAt copies s[at:] into b and returns the number of bytes copied.
func copyAt(b []byte, s string, at int) int {
	n := 0
	for n < len(b) && at+n < len(s) {
		b[n] = s[at+n]
		n++
	}
	return n
}

func (r *reader) ReadAt(b []byte, off int64) (n int, err error) {
	if off < 0 {
		return 0, errors.New("strings.Reader.ReadAt: negative offset")
	}
	if off >= int64(len(r.s)) {
		return 0, io.EOF
	}
	n = copyAt(b, r.s, int(off))
	if n < len(b) {
		err = io.EOF
	}
	return
}

func (r *reader) ReadByte() (byte, error) {
	r.prevRune = -1
	if r.i >= int64(len(r.s)) {
		return 0, io.EOF
	}
	b := r.s[r.i]
	r.i++
	return b, nil
}

func (r *reader) UnreadByte() error {
	if r.i <= 0 {
		return errors.New("strings.Reader.UnreadByte: at beginning of string")
	}
	r.prevRune = -1
	r.i--
	return nil
}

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
	ch, size = decodeAt(r.s, int(r.i))
	r.i += int64(size)
	return
}

func (r *reader) UnreadRune() error {
	if r.i <= 0 {
		return errors.New("strings.Reader.UnreadRune: at beginning of string")
	}
	if r.prevRune < 0 {
		return errors.New("strings.Reader.UnreadRune: previous operation was not ReadRune")
	}
	r.i = int64(r.prevRune)
	r.prevRune = -1
	return nil
}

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
		return 0, errors.New("strings.Reader.Seek: invalid whence")
	}
	if abs < 0 {
		return 0, errors.New("strings.Reader.Seek: negative position")
	}
	r.i = abs
	return abs, nil
}

func (r *reader) WriteTo(w io.Writer) (n int64, err error) {
	r.prevRune = -1
	if r.i >= int64(len(r.s)) {
		return 0, nil
	}
	b := appendRange(nil, r.s, int(r.i), len(r.s))
	m, err := w.Write(b)
	if m > len(b) {
		panic("strings.Reader.WriteTo: invalid WriteString count")
	}
	r.i += int64(m)
	n = int64(m)
	if m != len(b) && err == nil {
		err = io.ErrShortWrite
	}
	return
}

// NewReader returns a new Reader reading from s.
//
//gbc:param s=own
func NewReader(s string) *Reader { return &Reader{r: reader{s, 0, -1}} }

// The methods of Reader lock its state and call reader's.

// Len returns the number of bytes of the unread portion of the string.
func (r *Reader) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.Len()
}

// Size returns the original length of the underlying string.
func (r *Reader) Size() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int64(len(r.r.s))
}

// Read implements the io.Reader interface.
func (r *Reader) Read(b []byte) (n int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.Read(b)
}

// ReadAt implements the io.ReaderAt interface.
func (r *Reader) ReadAt(b []byte, off int64) (n int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.ReadAt(b, off)
}

// ReadByte implements the io.ByteReader interface.
func (r *Reader) ReadByte() (byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.ReadByte()
}

// UnreadByte implements the io.ByteScanner interface.
func (r *Reader) UnreadByte() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.UnreadByte()
}

// ReadRune implements the io.RuneReader interface.
func (r *Reader) ReadRune() (ch rune, size int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.ReadRune()
}

// UnreadRune implements the io.RuneScanner interface.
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

// WriteTo implements the io.WriterTo interface.
func (r *Reader) WriteTo(w io.Writer) (n int64, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.r.WriteTo(w)
}

// Reset resets the Reader to be reading from s.
//
//gbc:param s=own
func (r *Reader) Reset(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.r = reader{s, 0, -1}
}
