// //gbc:drop (M53 T2, P3): a method named Drop is GBC's destructor, so a
// Go file must acknowledge it; misplaced and malformed uses.
package main

import "fmt"

type Res struct{ name string }

func (r *Res) Drop() { fmt.Println("drop", r.name) } // CANNOT "method Drop is GBC's destructor"

type Val struct{ n int }

//gbc:drop // CANNOT "//gbc:drop: Drop needs a pointer receiver"
func (v Val) Drop() {}

type Args struct{ n int }

//gbc:drop // CANNOT "//gbc:drop: Drop must take no arguments and return nothing"
func (a *Args) Drop(n int) {}

func main() {
	r := &Res{"r"}
	fmt.Println(r.name, Val{}, &Args{})
}
