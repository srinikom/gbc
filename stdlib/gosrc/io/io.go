// Package io: GBC standard library (docs/design/0015-stdlib-io.md).
//
// Readers fill a mutable view; writers read a shared view. Wrappers
// (bufio) hold a borrow of the stream they wrap.
//
// Written in Go and lowered by go run ./stdlib/lower (M53 T4).
package io

import "errors"

// Reader reads up to len(p) bytes into p. At end of input it returns
// 0, EOF.
type Reader interface {
	//gbc:param p=mutview
	Read(p []byte) (int, error)
}

// Writer writes p, returning the number of bytes written and an error
// when that is less than len(p).
type Writer interface {
	//gbc:param p=view
	Write(p []byte) (int, error)
}

// Closer closes a stream; the method is mutating (0005), as closing
// changes the stream (*os.File implements it).
type Closer interface {
	//gbc:mut
	Close() error
}

// ReadCloser groups Read and Close (exec's StdoutPipe and StderrPipe).
type ReadCloser interface {
	Reader
	Closer
}

// WriteCloser groups Write and Close (exec's StdinPipe).
type WriteCloser interface {
	Writer
	Closer
}

// ByteReader reads and returns the next byte (bufio.Reader,
// bytes.Reader, strings.Reader); the method is mutating (M70).
type ByteReader interface {
	//gbc:mut
	ReadByte() (byte, error)
}

// ReaderAt reads len(p) bytes into p starting at offset off in the
// underlying input source (bytes.Reader, os.File; M71 for archive/zip).
// When it returns n < len(p), it returns a non-nil error.
type ReaderAt interface {
	//gbc:param p=mutview
	ReadAt(p []byte, off int64) (n int, err error)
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
//
//gbc:param r=ref
func ReadAll(r Reader) ([]byte, error) {
	var b []byte
	var chunk [4096]byte
	empties := 0
	for {
		n, err := r.Read(chunk[:])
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

// Seek whence values.
const (
	SeekStart   = 0 // relative to the origin of the file
	SeekCurrent = 1 // relative to the current offset
	SeekEnd     = 2 // relative to the end
)

var errInvalidWrite = errors.New("invalid write result")

// Copy copies from src to dst until EOF or an error, and returns the
// number of bytes copied; reaching EOF is not an error.
//
//gbc:param dst=ref src=ref
func Copy(dst Writer, src Reader) (written int64, err error) {
	var buf [32 * 1024]byte
	for {
		nr, er := src.Read(buf[:])
		if nr > 0 {
			nw, ew := dst.Write(buf[0:nr])
			if nw < 0 || nr < nw {
				nw = 0
				if ew == nil {
					ew = errInvalidWrite
				}
			}
			written += int64(nw)
			if ew != nil {
				return written, ew
			}
			if nr != nw {
				return written, ErrShortWrite
			}
		}
		if er != nil {
			if er != EOF {
				return written, er
			}
			return written, nil
		}
	}
}

// ErrShortBuffer means that a read required a longer buffer than was
// provided.
var ErrShortBuffer = errors.New("short buffer")

// ReadAtLeast reads from r into buf until it has read at least min
// bytes. It returns the number of bytes copied and an error if fewer
// bytes were read: EOF if none were, ErrUnexpectedEOF if some were;
// ErrShortBuffer if min is greater than len(buf).
//
//gbc:param r=ref buf=mutview
func ReadAtLeast(r Reader, buf []byte, min int) (n int, err error) {
	if len(buf) < min {
		return 0, ErrShortBuffer
	}
	for n < min && err == nil {
		var nn int
		nn, err = r.Read(buf[n:])
		n += nn
	}
	if n >= min {
		err = nil
	} else if n > 0 && err == EOF {
		err = ErrUnexpectedEOF
	}
	return n, err
}

// ReadFull reads exactly len(buf) bytes from r into buf: EOF if none
// were read, ErrUnexpectedEOF if only some were.
//
//gbc:param r=ref buf=mutview
func ReadFull(r Reader, buf []byte) (n int, err error) {
	min := len(buf) // read before buf is lent to ReadAtLeast
	return ReadAtLeast(r, buf, min)
}

// NopCloser returns a ReadCloser with a no-op Close method wrapping
// the provided Reader r (Go's; since M70). The ReadCloser owns r. Go
// returns a value that also implements WriterTo when r does; GBC's io
// has no WriterTo.
func NopCloser(r Reader) ReadCloser {
	return nopCloser{r}
}

type nopCloser struct {
	r Reader
}

//gbc:param p=mutview
func (c nopCloser) Read(p []byte) (int, error) { return c.r.Read(p) }

func (nopCloser) Close() error { return nil }

// Discard is a Writer on which all Write calls succeed without doing
// anything (Go's; since M70).
var Discard Writer = discard{}

type discard struct{}

//gbc:param p=view
func (discard) Write(p []byte) (int, error) {
	return len(p), nil
}

// WriteString is Write of a string (io.StringWriter's method in Go).
func (discard) WriteString(s string) (int, error) {
	return len(s), nil
}
