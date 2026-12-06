// gocompat

// container/ring in Go source (docs/design/0067-linked-containers.md
// decision 9): the ring.Ring owns its elements and a cursor; r =
// r.Next() moves the cursor. A moving average over a window of the last
// four samples, then two rings joined and split.
package main

import (
	"container/ring"
	"fmt"
)

type window struct {
	r *ring.Ring
	n int
}

func (w *window) add(v float64) {
	w.r.Value = v
	w.r = w.r.Next()
	if w.n < w.r.Len() {
		w.n++
	}
}

func (w *window) mean() float64 {
	sum := 0.0
	w.r.Do(func(p any) {
		if v, ok := p.(float64); ok {
			sum += v
		}
	})
	return sum / float64(w.n)
}

func main() {
	w := &window{r: ring.New(4)}
	for _, v := range []float64{1, 2, 3, 4, 5, 6, 10} {
		w.add(v)
		fmt.Printf("%.2f ", w.mean())
	}
	fmt.Println()

	a := ring.New(3)
	for i := 0; i < 3; i++ {
		a.Value = fmt.Sprint("a", i)
		a = a.Next()
	}
	b := ring.New(2)
	for i := 0; i < 2; i++ {
		b.Value = fmt.Sprint("b", i)
		b = b.Next()
	}
	ab := a.Link(b)
	ab.Do(func(p any) { fmt.Print(p, " ") })
	fmt.Println(ab.Len())
	cut := ab.Unlink(2)
	cut.Do(func(p any) { fmt.Print(p, " ") })
	fmt.Println(cut.Len(), ab.Len())
}
