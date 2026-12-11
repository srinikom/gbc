package main

// oklog/ulid's Monotonic shape (docs/design/0073-borrowing-struct-
// shapes.md decision 4, M97 T6): a bufio.Reader stored in an io.Reader
// field keeps its rejection; only a field of the library type itself
// (bufio.Reader, *bufio.Reader) makes the struct borrow its reader.

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

type Mono struct {
	io.Reader
	n int
}

func Monotonic(entropy io.Reader) *Mono {
	m := Mono{Reader: bufio.NewReader(entropy), n: 1} // CANNOT "it holds a borrowed interface (ref[io.Reader, a])"
	return &m
}

func main() {
	m := Monotonic(strings.NewReader("abc"))
	b := make([]byte, 2)
	k, _ := m.Read(b)
	fmt.Println(k, m.n)
}
