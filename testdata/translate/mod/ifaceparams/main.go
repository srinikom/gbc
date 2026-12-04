package main

import (
	"fmt"

	"example.com/ifaceparams/sink"
)

// Zero writes xs: sink.Sink.Put is pinned mutview, so it fits.
type Zero struct{}

func (z *Zero) Put(xs []int) { xs[0] = 0 }

type Letters struct{ next byte }

func (l *Letters) Fill(buf []byte) int {
	for i := range buf {
		buf[i] = 'a' + l.next
		l.next++
	}
	return len(buf)
}

func main() {
	xs := []int{4, 5, 6}
	c := &sink.Counter{}
	sink.Feed(c, xs)
	sink.Feed(&Zero{}, xs)
	fmt.Println(xs, c.N)
	buf := make([]byte, 3)
	n := sink.ReadAll(&Letters{}, buf)
	fmt.Println(n, string(buf))
}
