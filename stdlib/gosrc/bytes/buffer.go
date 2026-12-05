package bytes

// Adapted from Go's bytes/buffer.go (Copyright 2009 The Go Authors; BSD
// license). Bytes and Next return copies where Go returns a slice of the
// buffer, and ReadFrom/WriteTo are left out.

import (
	"errors"
	"io"
	"sync"
	"unicode/utf8"
)

// smallBufferSize is an initial allocation minimal capacity.
const smallBufferSize = 64

// A Buffer is a variable-sized buffer of bytes with Read and Write
// methods. The zero value is an empty buffer ready to use.
//
// Go's io.Reader and io.Writer take a shared receiver in GBC (0015), so
// a Buffer keeps its state behind a mutex: Read and Write lock it for
// the call, and a Buffer is usable wherever Go passes &buf as a reader
// or writer (fmt.Fprintf, io.ReadAll, log.New). Go's Buffer is not
// safe for concurrent use; GBC's is.
type Buffer struct {
	mu sync.Mutex //gbc:guards b
	b  buffer
}

// buffer is a Buffer's state.
type buffer struct {
	buf      []byte // contents are the bytes buf[off : len(buf)]
	off      int    // read at &buf[off], write at &buf[len(buf)]
	lastRead int    // last read operation, so that Unread* can work correctly
}

// The readOp constants describe the last action performed on the
// buffer, so that UnreadRune and UnreadByte can check for invalid
// usage: opReadRuneX for a rune of X bytes.
const (
	opRead      = -1 // any other read operation
	opInvalid   = 0  // non-read operation
	opReadRune1 = 1
	opReadRune2 = 2
	opReadRune3 = 3
	opReadRune4 = 4
)

// ErrTooLarge is passed to panic if memory cannot be allocated to store
// data in a buffer.
var ErrTooLarge = errors.New("bytes.Buffer: too large")
var errNegativeRead = errors.New("bytes.Buffer: reader returned negative count from Read")
var errUnreadByte = errors.New("bytes.Buffer: UnreadByte: previous operation was not a successful read")

// NewBuffer creates a Buffer with buf as its initial contents (the
// buffer owns buf).
func NewBuffer(buf []byte) *Buffer { return &Buffer{b: buffer{buf: buf}} }

// NewBufferString creates a Buffer with a copy of s as its initial
// contents.
func NewBufferString(s string) *Buffer {
	buf := []byte(s)
	return &Buffer{b: buffer{buf: buf}}
}

// Bytes returns a copy of the unread portion of the buffer.
func (b *buffer) Bytes() []byte { return dup(b.buf[b.off:]) }

// AvailableBuffer returns an empty buffer with b.Available() capacity
// (a fresh slice in GBC).
func (b *buffer) AvailableBuffer() []byte { return make([]byte, 0, cap(b.buf)-len(b.buf)) }

// String returns the contents of the unread portion of the buffer as a
// string. If the Buffer is a nil pointer, it returns "<nil>".
func (b *buffer) String() string {
	return string(b.buf[b.off:])
}

// Len returns the number of bytes of the unread portion of the buffer.
func (b *buffer) Len() int { return len(b.buf) - b.off }

// Cap returns the capacity of the buffer's underlying byte slice.
func (b *buffer) Cap() int { return cap(b.buf) }

// Available returns how many bytes are unused in the buffer.
func (b *buffer) Available() int { return cap(b.buf) - len(b.buf) }

// Truncate discards all but the first n unread bytes from the buffer.
func (b *buffer) Truncate(n int) {
	if n == 0 {
		b.Reset()
		return
	}
	b.lastRead = opInvalid
	if n < 0 || n > b.Len() {
		panic("bytes.Buffer: truncation out of range")
	}
	b.buf = b.buf[:b.off+n]
}

// Reset resets the buffer to be empty, keeping its storage.
func (b *buffer) Reset() {
	b.buf = b.buf[:0]
	b.off = 0
	b.lastRead = opInvalid
}

// grow makes room for n more bytes after the unread portion, sliding
// it down or reallocating; writes then append. (GBC slices cannot be
// resliced past their length.)
func (b *buffer) grow(n int) {
	m := b.Len()
	if m == 0 && b.off != 0 {
		b.Reset()
	}
	if cap(b.buf)-len(b.buf) >= n {
		return
	}
	c := cap(b.buf)
	if b.off > 0 && n <= c/2-m {
		// slide the unread bytes down (an element loop: GBC views of one
		// slice cannot overlap)
		for i := 0; i < m; i++ {
			b.buf[i] = b.buf[b.off+i]
		}
		b.buf = b.buf[:m]
		b.off = 0
		return
	}
	if c > (1<<63-1)-c-n {
		panic(ErrTooLarge)
	}
	size := 2*c + n
	if c == 0 && n <= smallBufferSize {
		size = smallBufferSize
	}
	nb := make([]byte, 0, size)
	nb = append(nb, b.buf[b.off:]...)
	b.buf = nb
	b.off = 0
}

// Grow grows the buffer's capacity, if necessary, to guarantee space for
// another n bytes.
func (b *buffer) Grow(n int) {
	if n < 0 {
		panic("bytes.Buffer.Grow: negative count")
	}
	b.grow(n)
}

// Write appends the contents of p to the buffer, growing the buffer as
// needed. The return value n is the length of p; err is always nil.
func (b *buffer) Write(p []byte) (n int, err error) {
	b.lastRead = opInvalid
	b.grow(len(p))
	b.buf = append(b.buf, p...)
	return len(p), nil
}

// WriteString appends the contents of s to the buffer.
func (b *buffer) WriteString(s string) (n int, err error) {
	b.lastRead = opInvalid
	b.grow(len(s))
	b.buf = append(b.buf, s...)
	return len(s), nil
}

// WriteByte appends the byte c to the buffer.
func (b *buffer) WriteByte(c byte) error {
	b.lastRead = opInvalid
	b.grow(1)
	b.buf = append(b.buf, c)
	return nil
}

// WriteRune appends the UTF-8 encoding of Unicode code point r to the
// buffer, returning its length.
func (b *buffer) WriteRune(r rune) (n int, err error) {
	b.lastRead = opInvalid
	b.grow(utf8.UTFMax)
	m := len(b.buf)
	//gbc:take
	b.buf = utf8.AppendRune(b.buf, r)
	return len(b.buf) - m, nil
}

// empty reports whether the unread portion of the buffer is empty.
func (b *buffer) empty() bool { return len(b.buf) <= b.off }

// Read reads the next len(p) bytes from the buffer or until the buffer
// is drained. The return value n is the number of bytes read. If the
// buffer has no data to return, err is io.EOF (unless len(p) is zero).
func (b *buffer) Read(p []byte) (n int, err error) {
	b.lastRead = opInvalid
	if b.empty() {
		b.Reset()
		if len(p) == 0 {
			return 0, nil
		}
		return 0, io.EOF
	}
	n = copy(p, b.buf[b.off:])
	b.off += n
	if n > 0 {
		b.lastRead = opRead
	}
	return n, nil
}

// Next returns a copy of the next n bytes from the buffer, advancing the
// buffer as if the bytes had been returned by Read.
func (b *buffer) Next(n int) []byte {
	b.lastRead = opInvalid
	m := b.Len()
	if n > m {
		n = m
	}
	data := dup(b.buf[b.off : b.off+n])
	b.off += n
	if n > 0 {
		b.lastRead = opRead
	}
	return data
}

// ReadByte reads and returns the next byte from the buffer. If no byte
// is available, it returns error io.EOF.
func (b *buffer) ReadByte() (byte, error) {
	if b.empty() {
		b.Reset()
		return 0, io.EOF
	}
	c := b.buf[b.off]
	b.off++
	b.lastRead = opRead
	return c, nil
}

// ReadRune reads and returns the next UTF-8-encoded Unicode code point
// from the buffer.
func (b *buffer) ReadRune() (r rune, size int, err error) {
	if b.empty() {
		b.Reset()
		return 0, 0, io.EOF
	}
	c := b.buf[b.off]
	if c < utf8.RuneSelf {
		b.off++
		b.lastRead = opReadRune1
		return rune(c), 1, nil
	}
	r, n := utf8.DecodeRune(b.buf[b.off:])
	b.off += n
	b.lastRead = n
	return r, n, nil
}

// UnreadRune unreads the last rune returned by ReadRune.
func (b *buffer) UnreadRune() error {
	if b.lastRead <= opInvalid {
		return errors.New("bytes.Buffer: UnreadRune: previous operation was not a successful ReadRune")
	}
	if b.off >= b.lastRead {
		b.off -= b.lastRead
	}
	b.lastRead = opInvalid
	return nil
}

// UnreadByte unreads the last byte returned by the most recent
// successful read operation that read at least one byte.
func (b *buffer) UnreadByte() error {
	if b.lastRead == opInvalid {
		return errUnreadByte
	}
	b.lastRead = opInvalid
	if b.off > 0 {
		b.off--
	}
	return nil
}

// ReadBytes reads until the first occurrence of delim in the input,
// returning a slice containing the data up to and including the
// delimiter. If ReadBytes encounters an error before finding a
// delimiter, it returns the data read before the error and the error
// itself (often io.EOF).
func (b *buffer) ReadBytes(delim byte) (line []byte, err error) {
	end, err := b.readSlice(delim)
	line = dup(b.buf[b.off:end])
	b.off = end
	b.lastRead = opRead
	return line, err
}

// readSlice returns the end of the data up to and including delim.
func (b *buffer) readSlice(delim byte) (int, error) {
	i := IndexByte(b.buf[b.off:], delim)
	if i < 0 {
		return len(b.buf), io.EOF
	}
	return b.off + i + 1, nil
}

// ReadString reads until the first occurrence of delim in the input,
// returning a string containing the data up to and including the
// delimiter.
func (b *buffer) ReadString(delim byte) (line string, err error) {
	end, err := b.readSlice(delim)
	line = string(b.buf[b.off:end])
	b.off = end
	b.lastRead = opRead
	return line, err
}

// The methods of Buffer lock its state and call buffer's.

// Bytes returns a copy of the unread portion of the buffer (Go returns
// a slice aliasing it).
func (b *Buffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Bytes()
}

// AvailableBuffer returns an empty slice with b.Available() capacity.
func (b *Buffer) AvailableBuffer() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.AvailableBuffer()
}

// String returns the contents of the unread portion of the buffer as a
// string.
func (b *Buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// Len returns the number of bytes of the unread portion of the buffer.
func (b *Buffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Len()
}

// Cap returns the capacity of the buffer's underlying byte slice.
func (b *Buffer) Cap() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Cap()
}

// Available returns how many bytes are unused in the buffer.
func (b *Buffer) Available() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Available()
}

// Truncate discards all but the first n unread bytes from the buffer.
func (b *Buffer) Truncate(n int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.b.Truncate(n)
}

// Reset resets the buffer to be empty, keeping its storage.
func (b *Buffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.b.Reset()
}

// Grow grows the buffer's capacity, if necessary, to guarantee space for
// another n bytes.
func (b *Buffer) Grow(n int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.b.Grow(n)
}

// Write appends the contents of p to the buffer. The return value n is
// the length of p; err is always nil.
func (b *Buffer) Write(p []byte) (n int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

// WriteString appends the contents of s to the buffer.
func (b *Buffer) WriteString(s string) (n int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.WriteString(s)
}

// WriteByte appends the byte c to the buffer.
func (b *Buffer) WriteByte(c byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.WriteByte(c)
}

// WriteRune appends the UTF-8 encoding of r to the buffer, returning its
// length.
func (b *Buffer) WriteRune(r rune) (n int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.WriteRune(r)
}

// Read reads the next len(p) bytes from the buffer or until the buffer
// is drained; at the end it returns io.EOF (unless len(p) is zero).
func (b *Buffer) Read(p []byte) (n int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Read(p)
}

// Next returns a copy of the next n bytes from the buffer, advancing the
// buffer as if the bytes had been returned by Read.
func (b *Buffer) Next(n int) []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Next(n)
}

// ReadByte reads and returns the next byte from the buffer, or io.EOF.
func (b *Buffer) ReadByte() (byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.ReadByte()
}

// ReadRune reads and returns the next UTF-8-encoded code point from the
// buffer.
func (b *Buffer) ReadRune() (r rune, size int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.ReadRune()
}

// UnreadRune unreads the last rune returned by ReadRune.
func (b *Buffer) UnreadRune() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.UnreadRune()
}

// UnreadByte unreads the last byte returned by the most recent
// successful read operation that read at least one byte.
func (b *Buffer) UnreadByte() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.UnreadByte()
}

// ReadBytes reads until the first occurrence of delim, returning the
// data up to and including it (or the data before an error, often
// io.EOF, and the error).
func (b *Buffer) ReadBytes(delim byte) (line []byte, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.ReadBytes(delim)
}

// ReadString is ReadBytes returning a string.
func (b *Buffer) ReadString(delim byte) (line string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.ReadString(delim)
}
