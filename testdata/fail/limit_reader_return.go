package main

// io.LimitReader's result borrows its reader (docs/design/0072-
// translator-corpus-gaps-4.md decision 7b): it cannot be returned as an
// owned io.Reader past the reader's function.

import (
	"fmt"
	"io"
	"strings"
)

func limited() io.Reader {
	r := strings.NewReader("x")
	return io.LimitReader(r, 1) // ERROR send "it holds a borrowed interface"
}

func main() {
	data, _ := io.ReadAll(limited())
	fmt.Println(string(data))
}
