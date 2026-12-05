// Consuming receivers and destructors (M57,
// docs/design/0044-consuming-receivers.md decisions 1-2): a value
// consumed by a //gbc:recv own method is destroyed when the method
// returns, unless the method moves it on; on an early return and on a
// panic it is destroyed exactly once. Go never calls Drop: the golden
// has the GBC destructor lines.
package main

import "fmt"

type Res struct {
	Name string
	Data []int
}

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.Name) }

// Close consumes the resource and reports its size.
//
//gbc:recv own
func (r Res) Close() int {
	fmt.Println("closing", r.Name)
	return len(r.Data)
}

// Keep consumes the resource and moves it into the result.
//
//gbc:recv own
func (r Res) Keep() Res {
	r.Name += "'"
	return r
}

// Check consumes the resource and panics on an empty one.
//
//gbc:recv own
func (r Res) Check() int {
	if len(r.Data) == 0 {
		panic("empty " + r.Name)
	}
	return len(r.Data)
}

func early(flag bool) int {
	a := Res{Name: "early", Data: []int{1}}
	if flag {
		return a.Close()
	}
	fmt.Println("not closed")
	return 0
}

func check(r Res) (n int) {
	defer func() {
		if p := recover(); p != nil {
			fmt.Println("recovered:", p)
			n = -1
		}
	}()
	return r.Check()
}

func main() {
	r := Res{Name: "r", Data: []int{1, 2}}
	fmt.Println("closed", r.Close())
	fmt.Println(early(true))
	fmt.Println(early(false))
	k := Res{Name: "k", Data: []int{3}}
	kept := k.Keep()
	fmt.Println("kept", kept.Name)
	box := &Res{Name: "boxed", Data: []int{4, 5, 6}}
	fmt.Println("box", box.Close())
	fmt.Println(check(Res{Name: "full", Data: []int{7}}))
	fmt.Println(check(Res{Name: "empty"}))
	fmt.Println("end")
}
