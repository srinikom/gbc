// gocompat
package main

// Values that are not thread-safe lent as interfaces within one goroutine
// (docs/design/0051-borrowed-interface-send.md): a reader and a writer
// whose state is //gbc:shared (rc[cell[state]], neither Send nor Sync)
// are lent as io.Reader / io.Writer to bufio and to a function taking an
// interface. Rejected before M44 ("a borrowed interface may be shared
// between goroutines"). The leak check covers the normal return, the
// early return and the panic below.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

//gbc:shared
type state struct {
	pos   int
	reads int
	limit int // a read after this many panics (0: never)
}

type chunky struct {
	data string
	st   *state
	step int
}

func (c chunky) Read(p []byte) (int, error) {
	c.st.reads++
	if c.st.limit > 0 && c.st.reads > c.st.limit {
		panic("reader broke")
	}
	if c.st.pos >= len(c.data) {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && n < c.step && c.st.pos+n < len(c.data) {
		p[n] = c.data[c.st.pos+n]
		n++
	}
	c.st.pos += n
	return n, nil
}

// A writer that counts bytes and fails after a limit.
type counting struct {
	st *state
}

var errFull = errors.New("full")

func (w counting) Write(p []byte) (int, error) {
	if w.st.limit > 0 && w.st.pos+len(p) > w.st.limit {
		return 0, errFull
	}
	w.st.pos += len(p)
	return len(p), nil
}

// total reads r to the end: r is only read, so it borrows (ref[io.Reader])
func total(r io.Reader) int {
	buf := make([]byte, 4)
	n := 0
	for {
		k, err := r.Read(buf)
		n += k
		if err != nil {
			return n
		}
	}
}

func words(data string) int {
	c := chunky{data: data, st: &state{}, step: 3}
	sc := bufio.NewScanner(c)
	sc.Split(bufio.ScanWords)
	n := 0
	for sc.Scan() {
		n++
	}
	fmt.Println("words:", n, "reads:", c.st.reads)
	return n
}

// an early return while the scanner borrows the reader
func find(data, word string) bool {
	c := chunky{data: data, st: &state{}, step: 2}
	sc := bufio.NewScanner(c)
	sc.Split(bufio.ScanWords)
	for sc.Scan() {
		if sc.Text() == word {
			fmt.Println("found", word, "after", c.st.pos, "bytes")
			return true
		}
	}
	return false
}

// a panic inside Read, through the scanner, recovered by the caller
func broken() (msg string) {
	defer func() {
		if s, ok := recover().(string); ok {
			msg = fmt.Sprintf("recovered: %s", s)
		}
	}()
	c := chunky{data: "one two three four five", st: &state{limit: 3}, step: 2}
	sc := bufio.NewScanner(c)
	for sc.Scan() {
		fmt.Println("line", sc.Text())
	}
	return "no panic"
}

func write(limit int) {
	st := &state{limit: limit}
	bw := bufio.NewWriterSize(counting{st}, 64)
	for i := 0; i < 5; i++ {
		fmt.Fprintf(bw, "line %d\n", i)
	}
	err := bw.Flush()
	fmt.Println("written:", st.pos, "err:", err)
}

func main() {
	words("alpha beta  gamma\ndelta")
	rd := chunky{data: "0123456789", st: &state{}, step: 3}
	n := total(rd)
	fmt.Println("total:", n, "reads:", rd.st.reads)
	fmt.Println(find("a bb ccc dddd", "ccc"), find("a bb", "zz"))
	fmt.Println(broken())
	write(0)
	write(20)
	fmt.Println(strings.Repeat("-", 3))
}
