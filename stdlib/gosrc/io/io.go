// Package io: GBC standard library (docs/design/0015-stdlib-io.md).
//
// Readers fill a mutable view; writers read a shared view. Wrappers
// (bufio) hold a borrow of the stream they wrap.
//
// Written in Go and lowered by go run ./stdlib/lower (M53 T4).
package io

import (
	"errors"
	"sync"
)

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

// ReadWriter groups Read and Write.
type ReadWriter interface {
	Reader
	Writer
}

// ReadWriteCloser groups Read, Write and Close (net.Conn;
// textproto.NewConn, M75).
type ReadWriteCloser interface {
	Reader
	Writer
	Closer
}

// Seeker sets the offset for the next Read (or Write) to offset,
// interpreted according to whence (SeekStart, SeekCurrent, SeekEnd),
// and returns the new offset relative to the start. Seek takes a shared
// receiver, as Read does (0015; M99 T6): an implementation keeps its
// position behind a lock (strings.Reader, bytes.Reader) or in the
// kernel (*os.File), so a type whose Seek changes its receiver does not
// implement it.
type Seeker interface {
	Seek(offset int64, whence int) (int64, error)
}

// ReadSeeker groups Read and Seek (http.ServeContent's content).
type ReadSeeker interface {
	Reader
	Seeker
}

// ReadSeekCloser groups Read, Seek and Close.
type ReadSeekCloser interface {
	Reader
	Seeker
	Closer
}

// ByteReader reads and returns the next byte (bufio.Reader,
// bytes.Reader, strings.Reader); the method is mutating (M70).
type ByteReader interface {
	//gbc:mut
	ReadByte() (byte, error)
}

// ByteScanner adds UnreadByte to ByteReader (bufio.Reader,
// bytes.Reader, strings.Reader; M73 for math/big's scanners).
type ByteScanner interface {
	ByteReader
	//gbc:mut
	UnreadByte() error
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
// read. A successful call returns err == nil, not EOF. Ported from Go
// 1.26: it reads into chunks of growing size (512 bytes, then 256 and
// half as much again each time, rounded up to Go's allocation size
// classes as append does there), so r sees Go's Read sizes, and copies
// the chunks into one right-sized slice at the end. The free capacity
// of a chunk is exposed by an in-place resize
// (docs/design/0066-translator-corpus-gaps-3.md decision 1).
//
//gbc:param r=ref
func ReadAll(r Reader) ([]byte, error) {
	b := make([]byte, 0, 512)
	next := 256
	var chunks [][]byte
	finalSize := 0
	for {
		l := len(b)
		b = b[:cap(b)]
		n, err := r.Read(b[l:])
		if n < 0 || n > len(b)-l {
			n = 0
		}
		b = b[:l+n]
		if err != nil {
			if err == EOF {
				err = nil
			}
			if len(chunks) == 0 {
				return b, err
			}
			finalSize += len(b)
			final := make([]byte, 0, finalSize)
			for _, c := range chunks {
				final = append(final, c...)
			}
			final = append(final, b...)
			return final, err
		}
		if cap(b)-len(b) < cap(b)/16 {
			finalSize += len(b)
			chunks = append(chunks, b)
			b = make([]byte, 0, roundupsize(next))
			next += next / 2
		}
	}
}

// sizeClasses are Go's small allocation size classes (runtime/sizeclasses.go).
var sizeClasses = []int{8, 16, 24, 32, 48, 64, 80, 96, 112, 128, 144, 160, 176, 192, 208, 224, 240, 256, 288, 320, 352, 384, 416, 448, 480, 512, 576, 640, 704, 768, 896, 1024, 1152, 1280, 1408, 1536, 1792, 2048, 2304, 2688, 3072, 3200, 3456, 4096, 4864, 5376, 6144, 6528, 6784, 6912, 8192, 9472, 9728, 10240, 10880, 12288, 13568, 14336, 16384, 18432, 19072, 20480, 21760, 24576, 27264, 28672, 32768}

// roundupsize is the capacity Go's append gives a byte slice of n
// elements made from nil: its size class, or whole 8 KiB pages above
// 32 KiB.
func roundupsize(n int) int {
	for _, c := range sizeClasses {
		if n <= c {
			return c
		}
	}
	return (n + 8191) / 8192 * 8192
}

// StringWriter is the interface that wraps the WriteString method.
type StringWriter interface {
	WriteString(s string) (n int, err error)
}

// WriteString writes the contents of the string s to w, which accepts
// a slice of bytes (Go calls w's WriteString when it has one; the bytes
// written are the same).
//
//gbc:param w=ref
func WriteString(w Writer, s string) (n int, err error) {
	return w.Write([]byte(s))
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

// LimitReader returns a Reader that reads from r but stops with EOF
// after n bytes. The underlying implementation is a *LimitedReader.
//
// GBC (docs/design/0072-translator-corpus-gaps-4.md decision 7b): the
// result is the *LimitedReader itself (Go: an io.Reader), a //gbc:borrows
// struct that borrows r, used while r lives and is not reassigned, as
// io.ReadAll(io.LimitReader(r, n)) does; an owned interface value cannot
// hold it (it holds a borrowed interface, 0051), so it is not stored in
// an io.Reader variable.
func LimitReader(r Reader, n int64) *LimitedReader { return &LimitedReader{R: r, N: n} }

// A LimitedReader reads from R but limits the amount of data returned
// to just N bytes. Each call to Read updates N to reflect the new
// amount remaining. Read returns EOF when N <= 0 or when the
// underlying R returns EOF.
//
// GBC: R borrows the reader; N is behind a lock (Read takes a shared
// receiver, as io.Reader's Read does in GBC), so a LimitedReader is
// made by LimitReader and its fields are not set or read directly.
//
//gbc:borrows
type LimitedReader struct {
	R  Reader     // underlying reader
	mu sync.Mutex //gbc:guards N
	N  int64      // max bytes remaining
}

//gbc:param p=mutview
func (l *LimitedReader) Read(p []byte) (n int, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.N <= 0 {
		return 0, EOF
	}
	if int64(len(p)) > l.N {
		p = p[0:l.N]
	}
	n, err = l.R.Read(p)
	l.N -= int64(n)
	return
}

// Discard is a Writer on which all Write calls succeed without doing
// anything (Go's; since M70).
var Discard Writer = discard{}

// NewDiscard returns a new Writer equivalent to Discard. A GBC extension
// (not in Go's io): the translator writes it where Go code gives Discard
// to a parameter that owns its writer (slog.NewTextHandler(io.Discard,
// nil), M99 T11), as crypto/rand.NewReader for rand.Reader; only
// identity comparison with Discard differs.
func NewDiscard() Writer { return discard{} }

type discard struct{}

//gbc:param p=view
func (discard) Write(p []byte) (int, error) {
	return len(p), nil
}

// WriteString is Write of a string (io.StringWriter's method in Go).
func (discard) WriteString(s string) (int, error) {
	return len(s), nil
}
