// //gbc:result ref on an interface method needs a pointer or slice
// result (M76): a result can only borrow through one.
package main

type Sized interface {
	//gbc:result ref // CANNOT "the method has no pointer or slice result: a result can only borrow through one"
	Len() int
}

type list []int

func (l list) Len() int { return len(l) }

func main() {
	var s Sized = list{1, 2}
	println(s.Len())
}
