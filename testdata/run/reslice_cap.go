// gocompat
// exit: 2
// stderr: panic: runtime error: slice bounds out of range [:9] with capacity 8
package main

// Re-slicing an owned slice up to its capacity
// (docs/design/0066-translator-corpus-gaps-3.md decision 1): for element
// types that own nothing, s = s[:hi] resizes s in place (the capacity
// and allocation stay, new slots read as zero) and return s[:hi] moves
// s and resizes it; hi beyond the capacity panics with Go's message.

import "fmt"

// nat is math/big's shape: make reuses z when it is large enough.
type nat []uint64

func (z nat) make(n int) nat {
	if n <= cap(z) {
		return z[:n] // reuse z
	}
	return make(nat, n, n+4)
}

func (z nat) norm() nat {
	i := len(z)
	for i > 0 && z[i-1] == 0 {
		i--
	}
	return z[0:i]
}

type point struct {
	x, y int32
	ok   bool
}

type block [2]uint16

// grow exposes the spare capacity of b (b is moved in and returned).
func grow(b []byte) []byte {
	return b[:cap(b)]
}

func main() {
	buf := make([]byte, 0, 8)
	buf = append(buf, 'g', 'o')
	buf = buf[:cap(buf)]
	fmt.Println(len(buf), cap(buf), buf)
	buf = buf[:2]
	fmt.Println(len(buf), cap(buf), string(buf))
	buf = buf[:]
	fmt.Println(len(buf), cap(buf))

	var z nat
	z = z.make(3)
	z[0], z[1] = 7, 9
	z = z.make(2)
	fmt.Println(z, len(z), cap(z))
	z = z.make(5)
	z[4] = 0
	z = z.norm()
	fmt.Println(z, len(z), cap(z))
	z = z.make(10)
	fmt.Println(len(z), cap(z))

	ps := make([]point, 1, 4)
	ps[0] = point{1, 2, true}
	ps = ps[0:3]
	ps[2].y = 5
	fmt.Println(ps, cap(ps))

	bs := make([]block, 0, 3)
	bs = append(bs, block{1, 2})
	bs = bs[:cap(bs)]
	fmt.Println(bs)

	g := make([]byte, 1, 4)
	g[0] = 'x'
	g = grow(g)
	fmt.Println(len(g), g)

	hi := 9
	buf = buf[:cap(buf)]
	fmt.Println("before")
	buf = buf[:hi]
	fmt.Println("unreachable", buf)
}
