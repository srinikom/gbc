// Pins the body contradicts (M48 T5, docs/design/0040-go-source-mode.md
// decision 4): GBC keeps the pinned mode and reports the write at its Go
// line, instead of widening the signature.
package main

import "fmt"

type Counter struct{ n int }

//gbc:param m=ref
func Set(m map[string]int, k string) {
	m[k] = 1 // CANNOT "cannot insert into map *m, which is behind a shared reference"
}

//gbc:param xs=view
func Fill(xs []int) {
	xs[0] = 7 // CANNOT "cannot assign to xs[_]: xs is a shared view"
}

//gbc:recv ref
func (c *Counter) Inc() {
	c.n++ // CANNOT "cannot assign to c.n, which is behind a shared reference"
}

func main() {
	m := map[string]int{}
	Set(m, "a")
	xs := []int{1}
	Fill(xs)
	c := &Counter{}
	c.Inc()
	fmt.Println(m, xs, c.n)
}
