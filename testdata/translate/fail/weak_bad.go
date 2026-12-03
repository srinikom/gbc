// //gbc:weak fields used in ways a weak handle cannot be (M48 T10).
package main

import "fmt"

type Counter struct {
	//gbc:weak // CANNOT "//gbc:weak: v must point to a struct type of this module"
	v *int
}

type Item struct{ n int }

type Holder struct {
	//gbc:weak
	item *Item
}

func main() {
	h := &Holder{item: &Item{n: 2}}
	p := &h.item // CANNOT "h.item is //gbc:weak: its address cannot be taken"
	fmt.Println((*p).n)
}
