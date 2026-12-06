// Package bufio: GBC standard library (docs/design/0015-stdlib-io.md).
//
// Scanner, Reader and Writer are borrowing structs: each holds a shared
// borrow of the io.Reader / io.Writer it wraps and cannot outlive it.
package bufio

import (
	"errors"
	"io"
	"unicode/utf8"
)

// Externs (runtime/gbc_std.h).

func indexByte(p view[byte], c byte) int
func copyString(dst mutview[byte], s ref[string], off int) int

var (
	ErrTooLong           = errors.New("bufio.Scanner: token too long")
	ErrNegativeAdvance   = errors.New("bufio.Scanner: SplitFunc returns negative advance count")
	ErrAdvanceTooFar     = errors.New("bufio.Scanner: SplitFunc returns advance count beyond input")
	ErrBadReadCount      = errors.New("bufio.Scanner: Read returned impossible count")
	ErrFinalToken        = errors.New("final token")
	ErrInvalidUnreadByte = errors.New("bufio: invalid use of UnreadByte")
	ErrInvalidUnreadRune = errors.New("bufio: invalid use of UnreadRune")
	ErrNegativeCount     = errors.New("bufio: negative count")
	ErrBufferFull        = errors.New("bufio: buffer full")
	// ErrWriterFailed is returned by a Writer after an earlier write
	// failed (that call returned the underlying error; GBC errors have
	// one owner, so it is not returned again).
	ErrWriterFailed = errors.New("bufio: earlier write failed")
)

const (
	// MaxScanTokenSize is the default maximum token size of a Scanner.
	MaxScanTokenSize = 64 * 1024
	startBufSize     = 4096
	defaultBufSize   = 4096
	minReadBufSize   = 16
	maxEmptyReads    = 100
	// RuneErrorToken may be returned by a split function as the token
	// start (and end) to produce the encoding of utf8.RuneError, which
	// is not a range of the input (ScanRunes uses it for invalid UTF-8).
	RuneErrorToken = -2
)

// Scanner reads tokens (lines by default) from a borrowed io.Reader.
//
// A split function reports the token as a range of data instead of a
// sub-slice: func(data view[byte], atEOF bool) (advance, start, end int,
// err error); start < 0 means "no token" (Go's nil token).
type Scanner[a lifetime] struct {
	r            ref[io.Reader, a]
	split        *func(data view[byte], atEOF bool) (int, int, int, error)
	maxTokenSize int
	buf          []byte
	start        int // first unprocessed byte in buf
	end          int // end of data in buf
	tokStart     int
	tokEnd       int
	tokRuneErr   bool
	runeErr      [3]byte
	err          error // sticky error (io.EOF at end of input)
	empties      int
	scanCalled   bool
	done         bool
}

// NewScanner returns a Scanner reading from r, splitting lines.
func NewScanner[a lifetime](r ref[io.Reader, a]) Scanner[a] {
	return Scanner[a]{r: r, split: ScanLines, maxTokenSize: MaxScanTokenSize, runeErr: [3]byte{0xEF, 0xBF, 0xBD}}
}

// Err returns the first non-EOF error encountered by the Scanner. The
// error is moved out: a second call returns nil.
func (s mut[Scanner[a]]) Err() error {
	if s.err == nil || s.err == io.EOF {
		return nil
	}
	s.done = true
	return take(s.err)
}

// Bytes returns the most recent token. The view borrows the Scanner:
// it cannot be used after the next call to Scan.
func (s ref[Scanner[a]]) Bytes() view[byte] {
	if s.tokRuneErr {
		return s.runeErr[:]
	}
	return s.buf[s.tokStart:s.tokEnd]
}

// Text returns a copy of the most recent token.
func (s ref[Scanner[a]]) Text() string {
	if s.tokRuneErr {
		return "�"
	}
	return string(s.buf[s.tokStart:s.tokEnd])
}

// Buffer sets the initial buffer (its full capacity is used) and the
// maximum token size. It panics if called after scanning started.
func (s mut[Scanner[a]]) Buffer(buf []byte, max int) {
	if s.scanCalled {
		panic("Buffer called after Scan")
	}
	for len(buf) < cap(buf) {
		buf = append(buf, 0)
	}
	s.buf = buf
	s.maxTokenSize = max
}

// Split sets the split function. It panics if called after scanning
// started.
func (s mut[Scanner[a]]) Split(split *func(data view[byte], atEOF bool) (int, int, int, error)) {
	if s.scanCalled {
		panic("Split called after Scan")
	}
	s.split = split
}

// Scan advances to the next token, available through Bytes or Text. It
// returns false at the end of input or on an error (see Err).
func (s mut[Scanner[a]]) Scan() bool {
	if s.done {
		return false
	}
	s.scanCalled = true
	s.tokStart, s.tokEnd, s.tokRuneErr = 0, 0, false
	// Loop until we have a token.
	for {
		// See if we can get a token with what we already have. If
		// we've run out of data but have an error, give the split
		// function a chance to recover any remaining, possibly
		// empty token.
		if s.end > s.start || s.err != nil {
			adv, ts, te, err := s.split(s.buf[s.start:s.end], s.err != nil)
			n := s.end - s.start
			if err != nil {
				if err == ErrFinalToken {
					s.done = true
					return s.setToken(ts, te, n)
				}
				s.setErr(err)
				s.done = true
				return false
			}
			base := s.start
			if !s.advance(adv) {
				s.done = true
				return false
			}
			if ts >= 0 || ts == RuneErrorToken {
				s.start = base
				ok := s.setToken(ts, te, n)
				s.start = base + adv
				if !ok {
					return false
				}
				if s.err == nil || adv > 0 {
					s.empties = 0
				} else {
					// Returning tokens not advancing input at EOF.
					s.empties++
					if s.empties > maxEmptyReads {
						panic("bufio.Scan: too many empty tokens without progressing")
					}
				}
				return true
			}
		}
		// We cannot generate a token with what we are holding. If
		// we've already hit EOF or an I/O error, we are done.
		if s.err != nil {
			s.start = 0
			s.end = 0
			s.done = true
			return false
		}
		// Must read more data. First, shift data to beginning of
		// buffer if there's lots of empty space or space is needed.
		if s.start > 0 && (s.end == len(s.buf) || s.start > len(s.buf)/2) {
			n := s.end - s.start
			for i := 0; i < n; i++ {
				s.buf[i] = s.buf[s.start+i]
			}
			s.end = n
			s.start = 0
		}
		// Is the buffer full? If so, resize.
		if s.end == len(s.buf) {
			if len(s.buf) >= s.maxTokenSize || len(s.buf) > (1<<62)/2 {
				s.setErr(ErrTooLong)
				s.done = true
				return false
			}
			newSize := len(s.buf) * 2
			if newSize == 0 {
				newSize = startBufSize
			}
			if newSize > s.maxTokenSize {
				newSize = s.maxTokenSize
			}
			nb := make([]byte, newSize)
			copy(mut(nb[:]), s.buf[s.start:s.end])
			s.end -= s.start
			s.start = 0
			s.buf = nb
		}
		// Finally we can read some input. Make sure we don't get stuck
		// with a misbehaving Reader.
		for loop := 0; ; {
			n, err := s.r.Read(mut(s.buf[s.end:]))
			if n < 0 || len(s.buf)-s.end < n {
				s.setErr(ErrBadReadCount)
				break
			}
			s.end += n
			if err != nil {
				s.setErr(err)
				break
			}
			if n > 0 {
				s.empties = 0
				break
			}
			loop++
			if loop > maxEmptyReads {
				s.setErr(io.ErrNoProgress)
				break
			}
		}
	}
}

// setToken records the token [ts, te) of the n bytes at s.start; ts < 0
// (other than RuneErrorToken) means no token.
func (s mut[Scanner[a]]) setToken(ts, te, n int) bool {
	if ts == RuneErrorToken {
		s.tokRuneErr = true
		return true
	}
	if ts < 0 {
		return false
	}
	if te < ts || te > n {
		panic("bufio.Scanner: SplitFunc returns a token range outside its input")
	}
	s.tokStart, s.tokEnd = s.start+ts, s.start+te
	return true
}

// advance consumes n bytes of the buffer. It reports whether the advance
// was legal.
func (s mut[Scanner[a]]) advance(n int) bool {
	if n < 0 {
		s.setErr(ErrNegativeAdvance)
		return false
	}
	if n > s.end-s.start {
		s.setErr(ErrAdvanceTooFar)
		return false
	}
	s.start += n
	return true
}

// setErr records the first error encountered.
func (s mut[Scanner[a]]) setErr(err error) {
	if s.err == nil || s.err == io.EOF {
		s.err = err
	}
}

// ScanBytes is a split function that returns each byte as a token.
func ScanBytes(data view[byte], atEOF bool) (int, int, int, error) {
	if atEOF && len(data) == 0 {
		return 0, -1, -1, nil
	}
	return 1, 0, 1, nil
}

// ScanRunes is a split function that returns each UTF-8-encoded rune as
// a token; invalid encodings produce U+FFFD (RuneErrorToken).
func ScanRunes(data view[byte], atEOF bool) (int, int, int, error) {
	if atEOF && len(data) == 0 {
		return 0, -1, -1, nil
	}
	// Fast path 1: ASCII.
	if data[0] < utf8.RuneSelf {
		return 1, 0, 1, nil
	}
	// Fast path 2: Correct UTF-8 decode without error.
	_, width := utf8.DecodeRune(data)
	if width > 1 {
		// It's a valid encoding. Width cannot be one for a correctly
		// encoded non-ASCII rune.
		return width, 0, width, nil
	}
	// We know it's an error: we have width==1 and implicitly r==utf8.RuneError.
	// Is the error because there wasn't a full rune to be decoded?
	if !atEOF && !utf8.FullRune(data) {
		// Incomplete; get more bytes.
		return 0, -1, -1, nil
	}
	// We have a real UTF-8 encoding error. Return a properly encoded
	// error rune but advance only one byte.
	return 1, RuneErrorToken, RuneErrorToken, nil
}

// ScanLines is a split function that returns each line of text,
// stripped of any trailing end-of-line marker ("\r?\n"). The last
// non-empty line of input is returned even if it has no newline.
func ScanLines(data view[byte], atEOF bool) (int, int, int, error) {
	if atEOF && len(data) == 0 {
		return 0, -1, -1, nil
	}
	if i := indexByte(data, '\n'); i >= 0 {
		// We have a full newline-terminated line.
		return i + 1, 0, dropCR(data, i), nil
	}
	// If we're at EOF, we have a final, non-terminated line. Return it.
	if atEOF {
		return len(data), 0, dropCR(data, len(data)), nil
	}
	// Request more data.
	return 0, -1, -1, nil
}

// dropCR returns the end of data[:end] without a terminal \r.
func dropCR(data view[byte], end int) int {
	if end > 0 && data[end-1] == '\r' {
		return end - 1
	}
	return end
}

// isSpace reports whether the character is a Unicode white space
// character (the same set as unicode.IsSpace).
func isSpace(r rune) bool {
	if r <= 'ÿ' {
		// Obvious ASCII ones: \t through \r plus space. Plus two Latin-1 oddballs.
		switch r {
		case ' ', '\t', '\n', '\v', '\f', '\r':
			return true
		case '\u0085', ' ':
			return true
		}
		return false
	}
	// High-valued ones.
	if ' ' <= r && r <= ' ' {
		return true
	}
	switch r {
	case ' ', ' ', ' ', ' ', ' ', '　':
		return true
	}
	return false
}

// ScanWords is a split function that returns each space-separated word
// of text, with surrounding spaces deleted. It never returns an empty
// token.
func ScanWords(data view[byte], atEOF bool) (int, int, int, error) {
	// Skip leading spaces.
	start := 0
	for width := 0; start < len(data); start += width {
		var r rune
		if c := data[start]; c < utf8.RuneSelf {
			r, width = rune(c), 1 // ASCII fast path
		} else {
			r, width = utf8.DecodeRune(data[start:])
		}
		if !isSpace(r) {
			break
		}
	}
	// Scan until space, marking end of word.
	for width, i := 0, start; i < len(data); i += width {
		var r rune
		if c := data[i]; c < utf8.RuneSelf {
			if c > ' ' {
				width = 1 // printable ASCII: never a space
				continue
			}
			r, width = rune(c), 1
		} else {
			r, width = utf8.DecodeRune(data[i:])
		}
		if isSpace(r) {
			return i + width, start, i, nil
		}
	}
	// If we're at EOF, we have a final, non-empty, non-terminated word. Return it.
	if atEOF && len(data) > start {
		return len(data), start, len(data), nil
	}
	// Request more data.
	return start, -1, -1, nil
}

// Reader buffers reads from a borrowed io.Reader.
type Reader[a lifetime] struct {
	r            ref[io.Reader, a]
	buf          []byte
	rpos         int
	wpos         int
	err          error
	lastByte     int
	lastRuneSize int
}

// NewReader returns a Reader with the default buffer size (4096).
func NewReader[a lifetime](r ref[io.Reader, a]) Reader[a] {
	return NewReaderSize(r, defaultBufSize)
}

// NewReaderSize returns a Reader whose buffer has at least size bytes.
func NewReaderSize[a lifetime](r ref[io.Reader, a], size int) Reader[a] {
	if size < minReadBufSize {
		size = minReadBufSize
	}
	return Reader[a]{r: r, buf: make([]byte, size), lastByte: -1, lastRuneSize: -1}
}

// Size returns the size of the underlying buffer in bytes.
func (b ref[Reader[a]]) Size() int { return len(b.buf) }

// Buffered returns the number of bytes that can be read from the buffer.
func (b ref[Reader[a]]) Buffered() int { return b.wpos - b.rpos }

// fill reads a new chunk into the buffer.
func (b mut[Reader[a]]) fill() {
	// Slide existing data to beginning.
	if b.rpos > 0 {
		n := b.wpos - b.rpos
		for i := 0; i < n; i++ {
			b.buf[i] = b.buf[b.rpos+i]
		}
		b.wpos = n
		b.rpos = 0
	}
	if b.wpos >= len(b.buf) {
		panic("bufio: tried to fill full buffer")
	}
	// Read new data: try a limited number of times.
	for i := maxEmptyReads; i > 0; i-- {
		n, err := b.r.Read(mut(b.buf[b.wpos:]))
		if n < 0 || n > len(b.buf)-b.wpos {
			panic("bufio: reader returned negative count from Read")
		}
		b.wpos += n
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

// readErr returns the pending error and clears it (as in Go).
func (b mut[Reader[a]]) readErr() error { return take(b.err) }

// Read reads up to len(p) bytes into p.
func (b mut[Reader[a]]) Read(p mutview[byte]) (int, error) {
	n := len(p)
	if n == 0 {
		if b.rpos < b.wpos {
			return 0, nil
		}
		return 0, b.readErr()
	}
	if b.rpos == b.wpos {
		if b.err != nil {
			return 0, b.readErr()
		}
		if len(p) >= len(b.buf) {
			// Large read, empty buffer: read directly into p.
			n, err := b.r.Read(p)
			if n > 0 {
				b.lastByte = int(p[n-1])
				b.lastRuneSize = -1
			}
			return n, err
		}
		b.rpos = 0
		b.wpos = 0
		n, err := b.r.Read(mut(b.buf[:]))
		b.wpos += n
		if err != nil {
			b.err = err
		}
		if n == 0 {
			return 0, b.readErr()
		}
	}
	// copy as much as we can
	n = copy(p, b.buf[b.rpos:b.wpos])
	b.rpos += n
	b.lastByte = int(b.buf[b.rpos-1])
	b.lastRuneSize = -1
	return n, nil
}

// WriteTo writes the buffered data and then the rest of the underlying
// reader's data to w until EOF (Go's io.WriterTo; Go also delegates to
// the reader's own WriteTo, which writes the same bytes). It returns the
// number of bytes written and the first error other than EOF.
func (b mut[Reader[a]]) WriteTo(w ref[io.Writer]) (int64, error) {
	b.lastByte = -1
	b.lastRuneSize = -1
	var n int64
	for {
		if b.rpos < b.wpos {
			m, err := w.Write(b.buf[b.rpos:b.wpos])
			if m < 0 || m > b.wpos-b.rpos {
				panic("bufio: writer returned negative count from Write")
			}
			b.rpos += m
			n += int64(m)
			if err != nil {
				return n, err
			}
			if b.rpos < b.wpos {
				return n, io.ErrShortWrite
			}
		}
		if b.err != nil {
			err := b.readErr()
			if err == io.EOF {
				err = nil
			}
			return n, err
		}
		b.rpos = 0
		b.wpos = 0
		b.fill()
	}
}

// Peek returns the next n bytes without advancing the reader. The view
// borrows the Reader: it cannot be used after the next read. If Peek
// returns fewer than n bytes, it also returns an error explaining why
// (ErrBufferFull if n is larger than the buffer).
func (b mut[Reader[a]]) Peek(n int) (view[byte], error) {
	if n < 0 {
		return b.buf[b.rpos:b.rpos], ErrNegativeCount
	}
	b.lastByte = -1
	b.lastRuneSize = -1
	for b.wpos-b.rpos < n && b.wpos-b.rpos < len(b.buf) && b.err == nil {
		b.fill() // b.wpos-b.rpos < len(b.buf) => buffer is not full
	}
	if n > len(b.buf) {
		return b.buf[b.rpos:b.wpos], ErrBufferFull
	}
	var err error
	if avail := b.wpos - b.rpos; avail < n {
		// not enough data in buffer
		n = avail
		err = b.readErr()
		if err == nil {
			err = ErrBufferFull
		}
	}
	return b.buf[b.rpos : b.rpos+n], err
}

// ReadByte reads and returns a single byte.
func (b mut[Reader[a]]) ReadByte() (byte, error) {
	b.lastRuneSize = -1
	for b.rpos == b.wpos {
		if b.err != nil {
			return 0, b.readErr()
		}
		b.fill() // buffer is empty
	}
	c := b.buf[b.rpos]
	b.rpos++
	b.lastByte = int(c)
	return c, nil
}

// UnreadByte unreads the last byte.
func (b mut[Reader[a]]) UnreadByte() error {
	if b.lastByte < 0 || b.rpos == 0 && b.wpos > 0 {
		return ErrInvalidUnreadByte
	}
	// b.rpos > 0 || b.wpos == 0
	if b.rpos > 0 {
		b.rpos--
	} else {
		// b.rpos == 0 && b.wpos == 0
		b.wpos = 1
	}
	b.buf[b.rpos] = byte(b.lastByte)
	b.lastByte = -1
	b.lastRuneSize = -1
	return nil
}

// ReadRune reads a single UTF-8 encoded character and returns the rune
// and its size in bytes. An invalid encoding consumes one byte and
// returns U+FFFD, 1.
func (b mut[Reader[a]]) ReadRune() (rune, int, error) {
	for b.rpos+utf8.UTFMax > b.wpos && !utf8.FullRune(b.buf[b.rpos:b.wpos]) && b.err == nil && b.wpos-b.rpos < len(b.buf) {
		b.fill() // b.wpos-b.rpos < len(buf) => buffer is not full
	}
	b.lastRuneSize = -1
	if b.rpos == b.wpos {
		return 0, 0, b.readErr()
	}
	r, size := rune(b.buf[b.rpos]), 1
	if r >= utf8.RuneSelf {
		r, size = utf8.DecodeRune(b.buf[b.rpos:b.wpos])
	}
	b.rpos += size
	b.lastByte = int(b.buf[b.rpos-1])
	b.lastRuneSize = size
	return r, size, nil
}

// UnreadRune unreads the last rune read by ReadRune.
func (b mut[Reader[a]]) UnreadRune() error {
	if b.lastRuneSize < 0 || b.rpos < b.lastRuneSize {
		return ErrInvalidUnreadRune
	}
	b.rpos -= b.lastRuneSize
	b.lastByte = -1
	b.lastRuneSize = -1
	return nil
}

// ReadString reads until the first occurrence of delim and returns the
// data up to and including it. If it hits an error first it returns the
// data read before the error and the error (often io.EOF).
func (b mut[Reader[a]]) ReadString(delim byte) (string, error) {
	var out []byte
	for {
		if i := indexByte(b.buf[b.rpos:b.wpos], delim); i >= 0 {
			out = append(out, b.buf[b.rpos:b.rpos+i+1]...)
			b.rpos += i + 1
			break
		}
		out = append(out, b.buf[b.rpos:b.wpos]...)
		b.rpos = b.wpos
		if b.err != nil {
			if len(out) > 0 {
				b.lastByte = int(out[len(out)-1])
				b.lastRuneSize = -1
			}
			return string(out), b.readErr()
		}
		b.fill()
	}
	b.lastByte = int(out[len(out)-1])
	b.lastRuneSize = -1
	return string(out), nil
}

// readSlice is ReadSlice returning the line as a range of the buffer.
func (b mut[Reader[a]]) readSlice(delim byte) (int, int, error) {
	s := 0 // search start index
	start, end := 0, 0
	var err error
	for {
		if i := indexByte(b.buf[b.rpos+s:b.wpos], delim); i >= 0 {
			i += s
			start, end = b.rpos, b.rpos+i+1
			b.rpos += i + 1
			break
		}
		if b.err != nil {
			start, end = b.rpos, b.wpos
			b.rpos = b.wpos
			err = b.readErr()
			break
		}
		if b.Buffered() >= len(b.buf) {
			b.rpos = b.wpos
			start, end = 0, len(b.buf)
			err = ErrBufferFull
			break
		}
		s = b.wpos - b.rpos // do not rescan area we scanned before
		b.fill()            // buffer is not full
	}
	if end > start {
		b.lastByte = int(b.buf[end-1])
		b.lastRuneSize = -1
	}
	return start, end, err
}

// ReadSlice reads until the first occurrence of delim in the input,
// returning a view of the bytes in the buffer (M75). The view borrows
// the Reader: it cannot be used after the next read. If ReadSlice
// encounters an error before finding a delimiter, it returns all the
// data in the buffer and the error itself (often io.EOF); it fails
// with ErrBufferFull if the buffer fills without a delim.
func (b mut[Reader[a]]) ReadSlice(delim byte) (view[byte], error) {
	start, end, err := b.readSlice(delim)
	return b.buf[start:end], err
}

// ReadLine is a low-level line-reading primitive, as Go's (M75): it
// returns a line without its end-of-line bytes ("\n" or "\r\n"),
// isPrefix when the line was too long for the buffer (the rest comes
// in later calls), and a nil error together with a non-empty line.
// The view borrows the Reader.
func (b mut[Reader[a]]) ReadLine() (view[byte], bool, error) {
	start, end, err := b.readSlice('\n')
	if err == ErrBufferFull {
		// Handle the case where "\r\n" straddles the buffer.
		if end > start && b.buf[end-1] == '\r' {
			// Put the '\r' back on buf and drop it from line.
			// Let the next call to ReadLine check for "\r\n".
			if b.rpos == 0 {
				// should be unreachable
				panic("bufio: tried to rewind past start of buffer")
			}
			b.rpos--
			end--
		}
		return b.buf[start:end], true, nil
	}
	if end == start {
		return b.buf[start:end], false, err
	}
	err = nil
	if b.buf[end-1] == '\n' {
		drop := 1
		if end-start > 1 && b.buf[end-2] == '\r' {
			drop = 2
		}
		end -= drop
	}
	return b.buf[start:end], false, err
}

// ReadBytes reads until the first occurrence of delim in the input,
// returning an owned slice of the data up to and including the
// delimiter (M75). If it hits an error first it returns the data read
// before the error and the error (often io.EOF).
func (b mut[Reader[a]]) ReadBytes(delim byte) ([]byte, error) {
	var out []byte
	for {
		start, end, err := b.readSlice(delim)
		out = append(out, b.buf[start:end]...)
		if err == ErrBufferFull {
			continue
		}
		return out, err
	}
}

// Discard skips the next n bytes, returning the number of bytes
// discarded (M75). If Discard skips fewer than n bytes, it also returns
// an error.
func (b mut[Reader[a]]) Discard(n int) (int, error) {
	if n < 0 {
		return 0, ErrNegativeCount
	}
	if n == 0 {
		return 0, nil
	}
	b.lastByte = -1
	b.lastRuneSize = -1
	remain := n
	for {
		skip := b.wpos - b.rpos
		if skip == 0 {
			b.fill()
			skip = b.wpos - b.rpos
		}
		if skip > remain {
			skip = remain
		}
		b.rpos += skip
		remain -= skip
		if remain == 0 {
			return n, nil
		}
		if b.err != nil {
			return n - remain, b.readErr()
		}
	}
}

// Writer buffers writes to a borrowed io.Writer. Call Flush to write the
// buffered data: a Writer does not flush when it is destroyed.
type Writer[a lifetime] struct {
	w      ref[io.Writer, a]
	buf    []byte
	n      int
	failed bool
}

// NewWriter returns a Writer with the default buffer size (4096).
func NewWriter[a lifetime](w ref[io.Writer, a]) Writer[a] {
	return NewWriterSize(w, defaultBufSize)
}

// NewWriterSize returns a Writer whose buffer has at least size bytes.
func NewWriterSize[a lifetime](w ref[io.Writer, a], size int) Writer[a] {
	if size <= 0 {
		size = defaultBufSize
	}
	return Writer[a]{w: w, buf: make([]byte, size)}
}

// Size returns the size of the underlying buffer in bytes.
func (b ref[Writer[a]]) Size() int { return len(b.buf) }

// Buffered returns the number of bytes written into the buffer.
func (b ref[Writer[a]]) Buffered() int { return b.n }

// Available returns how many bytes are unused in the buffer.
func (b ref[Writer[a]]) Available() int { return len(b.buf) - b.n }

// Flush writes any buffered data to the underlying io.Writer.
func (b mut[Writer[a]]) Flush() error {
	if b.failed {
		return ErrWriterFailed
	}
	if b.n == 0 {
		return nil
	}
	n, err := b.w.Write(b.buf[0:b.n])
	if n < b.n && err == nil {
		err = io.ErrShortWrite
	}
	if err != nil {
		if n > 0 && n < b.n {
			for i := 0; i < b.n-n; i++ {
				b.buf[i] = b.buf[n+i]
			}
		}
		b.n -= n
		b.failed = true
		return err
	}
	b.n = 0
	return nil
}

// Write writes the contents of p into the buffer, flushing as needed.
func (b mut[Writer[a]]) Write(p view[byte]) (int, error) {
	if b.failed {
		return 0, ErrWriterFailed
	}
	nn := 0
	for len(p) > len(b.buf)-b.n {
		n := 0
		if b.n == 0 {
			// Large write, empty buffer: write directly from p.
			m, err := b.w.Write(p)
			if err != nil {
				b.failed = true
				return nn + m, err
			}
			n = m
		} else {
			n = copy(mut(b.buf[b.n:]), p)
			b.n += n
			if err := b.Flush(); err != nil {
				return nn + n, err
			}
		}
		nn += n
		p = p[n:]
	}
	n := copy(mut(b.buf[b.n:]), p)
	b.n += n
	nn += n
	return nn, nil
}

// WriteString writes a string.
func (b mut[Writer[a]]) WriteString(s ref[string]) (int, error) {
	if b.failed {
		return 0, ErrWriterFailed
	}
	nn := 0
	for nn < len(*s) {
		if b.n == len(b.buf) {
			if err := b.Flush(); err != nil {
				return nn, err
			}
		}
		n := copyString(mut(b.buf[b.n:]), s, nn)
		b.n += n
		nn += n
	}
	return nn, nil
}

// WriteByte writes a single byte.
func (b mut[Writer[a]]) WriteByte(c byte) error {
	if b.failed {
		return ErrWriterFailed
	}
	if b.n == len(b.buf) {
		if err := b.Flush(); err != nil {
			return err
		}
	}
	b.buf[b.n] = c
	b.n++
	return nil
}

// WriteRune writes a single Unicode code point, returning the number of
// bytes written.
func (b mut[Writer[a]]) WriteRune(r rune) (int, error) {
	var enc [4]byte
	n := utf8.EncodeRune(mut(enc[:]), r)
	return b.Write(enc[:n])
}
