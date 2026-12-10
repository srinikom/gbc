package main

// io.LimitReader's result borrows its reader (docs/design/0072-
// translator-corpus-gaps-4.md decision 7b): the reader cannot be
// replaced while the LimitedReader is used.

import (
	"fmt"
	"io"
	"strings"
)

func main() {
	r := strings.NewReader("abc")
	lr := io.LimitReader(r, 2)
	r = strings.NewReader("other") // ERROR borrow "cannot assign to r because it is borrowed"
	data, _ := io.ReadAll(lr)
	fmt.Println(string(data), r.Len())
}
