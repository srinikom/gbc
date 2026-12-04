package main

import (
	"fmt"

	"example.com/ifaceparams/sink"
)

// Zero writes xs: sink.Sink.Put is pinned mutview, so it fits.
type Zero struct{}

func (z ref[Zero]) Put(xs mutview[int]) { xs[0] = 0 }

type Letters struct{ next byte }

func (l mut[Letters]) Fill(buf mutview[byte]) int {
	for i := range buf {
		buf[i] = 'a' + l.next
		l.next++
	}
	return len(buf)
}

func main() {
	xs := []int{4, 5, 6}
	c := &sink.Counter{}
	sink.Feed(mut(*c), mut(xs[:]))
	_t1 := &Zero{}
	sink.Feed(mut(*_t1), mut(xs[:]))
	fmt.Println(xs, c.N)
	buf := make([]byte, 3)
	_t2 := &Letters{}
	n := sink.ReadAll(mut(*_t2), mut(buf[:]))
	fmt.Println(n, string(buf))
}
