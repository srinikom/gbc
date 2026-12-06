// gocompat
package main

// An untyped nil where GBC expects a view (a read-only or written-in-place
// []T parameter) is the empty view of no storage
// (docs/design/0066-translator-corpus-gaps-3.md decision 3): len 0,
// nothing to read or write, as a nil slice in Go.

import (
	"bytes"
	"crypto/subtle"
	"fmt"
)

type counter struct{ n int }

func (c *counter) UnmarshalBinary(b []byte) error {
	c.n = len(b)
	return nil
}

func sum(xs []int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

func fill(xs []int, v int) int {
	for i := range xs {
		xs[i] = v
	}
	return len(xs)
}

func main() {
	var c counter
	fmt.Println(c.UnmarshalBinary(nil), c.n)
	fmt.Println(bytes.Equal(nil, []byte{}), bytes.HasPrefix([]byte("ab"), nil))
	fmt.Println(subtle.XORBytes(make([]byte, 1), nil, []byte{1}))
	fmt.Println(sum(nil), fill(nil, 3), sum([]int{1, 2}))
}
