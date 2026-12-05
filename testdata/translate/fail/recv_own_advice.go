// A method that moves part of its borrowed value receiver (M57,
// docs/design/0044-consuming-receivers.md decision 1): the advice is to
// pin the receiver owned with //gbc:recv own.
package main

import "fmt"

type Res struct{ Name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.Name) }

type Holder struct{ r Res }

func (h Holder) Take() Res { return h.r } // CANNOT "the receiver h is borrowed; add //gbc:recv own above Take if Take consumes it (its callers then move it)"

func main() {
	h := Holder{r: Res{"a"}}
	r := h.Take()
	fmt.Println(r.Name)
}
