// gocompat
package main

// crypto/rand.Reader copied where an owned value is needed (google/uuid's
// var rander = rand.Reader; docs/design/0074-globals-written-after-
// start.md decision 5 (a)): GBC stores a fresh, equivalent reader
// (rand.NewReader(), an empty struct reading the OS), since a global
// cannot move out of another package's global. A package-level
// initializer, a local, a struct field and a returned value; the bytes
// are random, so only lengths and errors are printed.

import (
	"crypto/rand"
	"fmt"
	"io"
)

var rander = rand.Reader

type source struct {
	r    io.Reader
	name string
}

func pick() io.Reader { return rand.Reader }

func read16(r io.Reader) (int, error) {
	var b [16]byte
	return io.ReadFull(r, b[:])
}

func main() {
	fmt.Println(read16(rander))
	r := rand.Reader
	fmt.Println(read16(r))
	s := source{r: rand.Reader, name: "field"}
	n, err := read16(s.r)
	fmt.Println(s.name, n, err)
	fmt.Println(read16(pick()))
	fmt.Println(read16(rand.Reader)) // a borrow: Reader itself
}
