//go:build gbc

// stdin: "alpha beta\r\n\ngamma\nno newline at end"
package main

// bufio and io (docs/design/0015-stdlib-io.md): Scanner, Reader and
// Writer borrow the stream they wrap; split functions report token
// ranges; Text copies, Bytes borrows the scanner; Err moves the error out.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// A user-defined reader: hands out its data a few bytes at a time. Its
// position is behind a mutex: a value lent as ref[io.Reader] must be
// Sync (the borrowed interface could be shared between goroutines).
type chunky struct {
	data string
	pos  mutex[int]
	step int
}

func (c ref[chunky]) Read(p mutview[byte]) (int, error) {
	g := c.pos.Lock()
	pos := *g
	if pos >= len(c.data) {
		g.Unlock()
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && n < c.step && pos+n < len(c.data) {
		p[n] = c.data[pos+n]
		n++
	}
	*g = pos + n
	g.Unlock()
	return n, nil
}

// A writer that fails after accepting limit bytes.
type failing struct {
	limit int
	got   mutex[int]
}

var errDiskFull = errors.New("disk full")

func (w ref[failing]) Write(p view[byte]) (int, error) {
	g := w.got.Lock()
	got := *g
	if got+len(p) > w.limit {
		g.Unlock()
		return 0, errDiskFull
	}
	*g = got + len(p)
	g.Unlock()
	return len(p), nil
}

// A custom split function (GBC signature): comma-separated fields.
func scanCommas(data view[byte], atEOF bool) (int, int, int, error) {
	for i := 0; i < len(data); i++ {
		if data[i] == ',' {
			return i + 1, 0, i, nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), 0, len(data), nil
	}
	return 0, -1, -1, nil
}

func stdinLines() {
	sc := bufio.NewScanner(&os.Stdin)
	for sc.Scan() {
		fmt.Printf("line %q (%d bytes)\n", sc.Text(), len(sc.Bytes()))
	}
	fmt.Println("stdin err:", sc.Err())
}

func words() {
	r := chunky{data: "  the quick\tbrown\n\n fox  jumps over the lazy dog ", step: 3}
	sc := bufio.NewScanner(&r)
	sc.Split(bufio.ScanWords)
	var ws []string
	for sc.Scan() {
		ws = append(ws, sc.Text())
	}
	fmt.Printf("%d words %q\n", len(ws), ws)
}

func runes() {
	r := chunky{data: "aé\xffz€", step: 1}
	sc := bufio.NewScanner(&r)
	sc.Split(bufio.ScanRunes)
	for sc.Scan() {
		fmt.Printf("%q ", sc.Text())
	}
	fmt.Println()
	r2 := chunky{data: "xyz", step: 2}
	sc2 := bufio.NewScanner(&r2)
	sc2.Split(bufio.ScanBytes)
	n := 0
	for sc2.Scan() {
		b := sc2.Bytes() // borrows sc2 until the next Scan
		n += int(b[0])
	}
	fmt.Println("byte sum", n)
}

func custom() {
	r := chunky{data: "a,bb,,ccc,", step: 4}
	sc := bufio.NewScanner(&r)
	sc.Split(scanCommas)
	for sc.Scan() {
		fmt.Printf("[%s]", sc.Text())
	}
	fmt.Println()
}

func tooLong() {
	r := chunky{data: "short\n" + strings.Repeat(&"x", 100) + "\nnever reached\n", step: 7}
	sc := bufio.NewScanner(&r)
	sc.Buffer(make([]byte, 0, 8), 32)
	for sc.Scan() {
		fmt.Println("token", sc.Text())
	}
	err := sc.Err()
	fmt.Println(err, err == bufio.ErrTooLong, sc.Err(), sc.Scan())
}

func reader() {
	name := "r.txt"
	content := []byte("héllo\nworld\nlast")
	if err := os.WriteFile(&name, content[:], 0o644); err != nil {
		return
	}
	f, err := os.Open(&name)
	if err != nil {
		return
	}
	br := bufio.NewReaderSize(&f, 16)
	c, _ := br.ReadByte()
	fmt.Println(string(rune(c)), br.UnreadByte(), br.UnreadByte())
	r, size, err := br.ReadRune()
	fmt.Println(string(r), size, err)
	r, size, err = br.ReadRune()
	fmt.Println(string(r), size, err, br.UnreadRune(), br.UnreadRune())
	for {
		line, err := br.ReadString('\n')
		fmt.Printf("%q %v\n", line, err)
		if err != nil {
			break
		}
	}
	_, err = br.ReadByte()
	fmt.Println(err == io.EOF)
	os.Remove(&name)
}

func writer() {
	w := bufio.NewWriterSize(&os.Stdout, 8)
	fmt.Println(w.Size(), w.Available(), w.Buffered())
	w.WriteString(&"abc")
	fmt.Println(w.Available(), w.Buffered())
	w.WriteString(&"defghijk-and-more\n") // larger than the buffer
	w.WriteRune('ü')
	w.WriteByte('\n')
	fmt.Fprintf(mut(w), "%d-%s\n", 12, "fmt")
	fmt.Println(w.Flush(), w.Buffered())

	sink := failing{limit: 10}
	fw := bufio.NewWriterSize(&sink, 4)
	n, err := fw.WriteString(&"0123456789")
	fmt.Println(n, err)
	n, err = fw.WriteString(&"overflow")
	fmt.Println(n, err, errors.Is(&err, &errDiskFull))
	fmt.Println(fw.Flush())
	fmt.Println(fw.WriteByte('x'))
}

func main() {
	stdinLines()
	words()
	runes()
	custom()
	tooLong()
	reader()
	writer()
}
