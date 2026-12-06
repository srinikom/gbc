// A variable stored in a struct literal under a field of the same name
// and used afterwards (M71 T1): the copy is made of the value, not of
// the field name (&w{ch: clone(ch)}; previously clone(ch): ch).
package main

import "fmt"

type w struct {
	ch   chan int
	name string
}

func (x *w) send(v int) { x.ch <- v }

func main() {
	ch := make(chan int, 3)
	name := "sink"
	x := &w{ch: ch, name: name}
	x.send(1)
	x.send(2)
	close(ch)
	for v := range ch {
		fmt.Println(name, v)
	}
}
