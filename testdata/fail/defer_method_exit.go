// A deferred method call borrows its receiver only at exit
// (docs/design/0066-translator-corpus-gaps-3.md decision 8) when the
// receiver is a local pointer the function never changes; reassigned,
// it keeps the receiver borrowed from the defer on (Go evaluated the
// old pointer), so a later use conflicts.
package main

import "fmt"

type res struct{ items []int }

func (r *res) Close() { fmt.Println("close", len(r.items)) }

func main() {
	r := &res{items: []int{1}}
	defer r.Close()
	r = &res{} // ERROR borrow "cannot assign to r because it is borrowed"
	fmt.Println(len(r.items))
}
