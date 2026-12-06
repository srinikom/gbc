// gocompat
// Untyped constants in non-constant shifts take the type of their
// context (docs/design/0063-translator-corpus-gaps-2.md decision 2), as
// Go's spec says: the constant gets the type it would have if the
// shift were replaced by the constant alone.
package main

import "fmt"

func mask16(k uint) uint16 {
	return 1<<k - 1 // the result type: uint16
}

func bit(n int64, k uint) bool {
	return 1<<k < n // compared with an int64: the shift is int64
}

func main() {
	k := 3
	var u uint64 = 1 << k
	f := uint8(1<<k) | 1
	var x uint32
	x |= 1 << k
	x |= 0x80 << (k + 2)
	fmt.Println(u, f, x)
	fmt.Println(mask16(4), mask16(16), bit(100, 6), bit(100, 7))
	big := 40
	var w uint64 = 1<<big | 1<<(big+20)
	fmt.Println(w)
	var b byte = 1<<7 >> k // still a byte
	fmt.Println(b)
	n := 1 << k // no context: int
	fmt.Printf("%T %v\n", n, n)
	var i8 int8 = 1 << 6 >> k
	fmt.Println(i8)
	s := []uint64{1 << big, 3 << k}
	fmt.Println(s)
	fmt.Println(uint64(1<<big) + uint64(1)<<k)
	k9 := 9
	var o uint8 = 1<<k9 | 1 // overflows uint8: wraps as in Go
	fmt.Println(o)
}
