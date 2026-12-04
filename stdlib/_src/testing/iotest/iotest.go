// Package iotest: GBC standard library (docs/design/0014-stdlib.md).
// Readers and writers useful in tests, with Go's behaviour.
//
// The wrappers are borrowing structs, as in bufio: each holds a shared
// borrow of the io.Reader / io.Writer it wraps and cannot outlive it.
// A constructor returns the wrapper itself (Go returns an io.Reader);
// lend it where an io.Reader is wanted: io.ReadAll(&r). Read and Write
// take a shared receiver, so a wrapper's state sits behind a mutex (a
// value lent as an io.Reader must be Sync). NewReadLogger and
// NewWriteLogger are not provided (GBC has no package log).
package iotest

import (
	"errors"
	"fmt"
	"io"
)

// ErrTimeout is the error returned by a TimeoutReader.
var ErrTimeout = errors.New("timeout")

// OneByteReaderT reads one byte per Read call from the reader it wraps.
type OneByteReaderT[a lifetime] struct {
	r ref[io.Reader, a]
}

// OneByteReader returns a reader that implements each non-empty Read
// by reading one byte from r.
func OneByteReader[a lifetime](r ref[io.Reader, a]) OneByteReaderT[a] {
	return OneByteReaderT[a]{r: r}
}

func (r ref[OneByteReaderT[a]]) Read(p mutview[byte]) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return r.r.Read(mut(p[0:1]))
}

// HalfReaderT reads half as many bytes as requested.
type HalfReaderT[a lifetime] struct {
	r ref[io.Reader, a]
}

// HalfReader returns a reader that implements Read by reading half as
// many requested bytes from r.
func HalfReader[a lifetime](r ref[io.Reader, a]) HalfReaderT[a] {
	return HalfReaderT[a]{r: r}
}

func (r ref[HalfReaderT[a]]) Read(p mutview[byte]) (int, error) {
	return r.r.Read(mut(p[0 : (len(p)+1)/2]))
}

// DataErrReaderT returns the final error with the last data.
//
// Its state is two mutexes, locked in field order: the unread data is
// data[pos[0]:pos[1]]. (Not one mutex of an unexported struct: the C
// package tree declares mutex[T] of an unexported struct T in the
// public header and T in the private one.)
type DataErrReaderT[a lifetime] struct {
	r    ref[io.Reader, a]
	pos  mutex[[2]int]
	data mutex[[1024]byte]
}

// DataErrReader returns a reader that returns the final error with the
// last data read, instead of by itself with zero bytes of data.
func DataErrReader[a lifetime](r ref[io.Reader, a]) DataErrReaderT[a] {
	return DataErrReaderT[a]{r: r}
}

func (r ref[DataErrReaderT[a]]) Read(p mutview[byte]) (int, error) {
	g := r.pos.Lock()
	d := r.data.Lock()
	n := 0
	var err error
	for {
		if g[0] == g[1] {
			n1, err1 := r.r.Read(mut(d[:]))
			g[0], g[1] = 0, n1
			err = err1
		}
		if n > 0 || err != nil {
			break
		}
		for n < len(p) && g[0]+n < g[1] {
			p[n] = d[g[0]+n]
			n++
		}
		g[0] += n
	}
	d.Unlock()
	g.Unlock()
	return n, err
}

// TimeoutReaderT fails its second Read.
type TimeoutReaderT[a lifetime] struct {
	r     ref[io.Reader, a]
	count mutex[int]
}

// TimeoutReader returns ErrTimeout on the second read with no data.
// Subsequent calls to read succeed.
func TimeoutReader[a lifetime](r ref[io.Reader, a]) TimeoutReaderT[a] {
	return TimeoutReaderT[a]{r: r}
}

func (r ref[TimeoutReaderT[a]]) Read(p mutview[byte]) (int, error) {
	g := r.count.Lock()
	*g = *g + 1
	c := *g
	g.Unlock()
	if c == 2 {
		return 0, ErrTimeout
	}
	return r.r.Read(p)
}

// ErrReaderT returns its error from every Read.
type ErrReaderT struct {
	err mutex[error]
}

// cloneableError is an error whose value can be copied: errors.New
// values and sentinel errors are, and a copy keeps the identity (==).
type cloneableError interface {
	cloneable
	Error() string
}

// ErrReader returns a reader that returns 0, err from all Read calls.
// An error has one owner: Read returns a copy of err, or, if err cannot
// be cloned (it has a Drop method or holds another error, as an
// fmt.Errorf %w error does), err itself the first time and a new error
// with the same text afterwards.
func ErrReader(err error) ErrReaderT {
	return ErrReaderT{err: mutex(err)}
}

func (r ref[ErrReaderT]) Read(p mutview[byte]) (int, error) {
	g := r.err.Lock()
	var out error
	if c, ok := (*g).(cloneableError); ok {
		out = clone(c)
	} else if *g != nil {
		out = take(*g)
		*g = errors.New(out.Error())
	}
	g.Unlock()
	return 0, out
}

// TruncateWriterT writes to a borrowed writer and stops silently after
// n bytes.
type TruncateWriterT[a lifetime] struct {
	w ref[io.Writer, a]
	n mutex[int64]
}

// TruncateWriter returns a Writer that writes to w but stops silently
// after n bytes.
func TruncateWriter[a lifetime](w ref[io.Writer, a], n int64) TruncateWriterT[a] {
	return TruncateWriterT[a]{w: w, n: mutex(n)}
}

func (t ref[TruncateWriterT[a]]) Write(p view[byte]) (int, error) {
	g := t.n.Lock()
	if *g <= 0 {
		g.Unlock()
		return len(p), nil
	}
	n := len(p)
	if int64(n) > *g {
		n = int(*g)
	}
	n, err := t.w.Write(p[0:n])
	*g = *g - int64(n)
	g.Unlock()
	if err == nil {
		n = len(p)
	}
	return n, err
}

// smallByteReader reads 1, 2, 3, 1, 2, 3, ... bytes per call. Its state
// is {offset, last count}. (An array, not an unexported struct: the C
// package tree declares mutex[T] of an unexported struct T held by an
// unexported type in the public header and T in the private one.)
type smallByteReader[a lifetime] struct {
	r  ref[io.Reader, a]
	st mutex[[2]int]
}

func (r ref[smallByteReader[a]]) Read(p mutview[byte]) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	g := r.st.Lock()
	g[1] = g[1]%3 + 1
	n := g[1]
	if n > len(p) {
		n = len(p)
	}
	n, err := r.r.Read(mut(p[0:n]))
	if err != nil && err != io.EOF {
		err = fmt.Errorf("Read(%d bytes at offset %d): %v", n, g[0], err)
	}
	g[0] += n
	g.Unlock()
	return n, err
}

// TestReader tests that reading from r returns the expected file
// content. It does reads of different sizes, until EOF. GBC's io has no
// Seeker or ReaderAt, so Go's Seek and ReadAt checks are not made.
func TestReader(r ref[io.Reader], content view[byte]) error {
	if len(content) > 0 {
		var none [0]byte
		n, err := r.Read(mut(none[:]))
		if n != 0 || err != nil {
			return fmt.Errorf("Read(0) = %d, %v, want 0, nil", n, err)
		}
	}
	sr := smallByteReader{r: r}
	data, err := io.ReadAll(&sr)
	if err != nil {
		return err
	}
	if !equal(data[:], content) {
		return fmt.Errorf("ReadAll(small amounts) = %q\n\twant %q", data, clone(content))
	}
	var buf [10]byte
	n, err := r.Read(mut(buf[:]))
	if n != 0 || err != io.EOF {
		return fmt.Errorf("Read(10) at EOF = %v, %v, want 0, EOF", n, err)
	}
	return nil
}

func equal(a, b view[byte]) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
