package main

// Scan destinations (M80 T2, docs/design/0076-database-sql.md decision 1
// (A)): a ...mut[any] list captured by a function literal or a
// goroutine and a []any of pointers spread into
// the list (a slice cannot hold borrows: today's messages) are rejected.
// See also scan_dest.go and scan_dest_keep.go.

import "fmt"

//gbc:param dest=mut
func scan(dest ...any) {}

//gbc:param dest=mut
func closure(dest ...any) func() int {
	return func() int { return len(dest) } // ERROR lifetime "owning closure cannot capture dest (type mutview[mut[any]])"
}

//gbc:param dest=mut
func goroutine(dest ...any) {
	go func() { fmt.Println(len(dest)) }() // ERROR lifetime "owning closure cannot capture dest (type mutview[mut[any]])"
}

func main() {
	var a, b int
	ptrs := []any{&a, &b} // ERROR type "as any value in slice literal: an owned interface value cannot be made from a reference"
	scan(ptrs...)         // ERROR type "cannot use ptrs (type []any) as []mut[any] value in argument to scan"
	vals := make([]int, 2)
	dyn := make([]any, 2)
	for i := range vals {
		dyn[i] = &vals[i] // ERROR type "cannot use &vals[i] (type ref[int]) as any value in assignment"
	}
	scan(dyn...) // ERROR type "cannot use dyn (type []any) as []mut[any] value in argument to scan"
	fmt.Println(closure(&a)(), a, b)
	goroutine(&b)
}
