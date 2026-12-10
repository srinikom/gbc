package main

// An any variable as a Scan destination (M80 T2, docs/design/0076-database-sql.md
// decision 1 (A), "lend the slot"): &v of an any variable passed to a
// ...any parameter pinned //gbc:param dest=mut lends the variable
// itself, which the callee's case *any replaces. The variable is
// exclusively borrowed for the call (lent twice, or read by a closure
// while lent, conflicts), and the callee cannot replace the variable
// while a borrow of its old value is live. What the callee may store is
// in scan_dest_slot_types.go.

import "fmt"

type Row struct{ cols []string }

//gbc:param v=mut
func assign(v any, src string) {
	switch d := v.(type) {
	case *any:
		*d = src
	}
}

//gbc:param dest=mut
func (r *Row) Scan(dest ...any) error {
	for i := range dest {
		assign(dest[i], r.cols[i])
	}
	return nil
}

//gbc:param v=mut
func replaceHeld(v any) {
	switch d := v.(type) {
	case *any:
		if s, ok := (*d).(string); ok {
			*d = 1 // ERROR borrow "cannot borrow *d as mutable because it is also borrowed as shared"
			fmt.Println(s)
		}
	}
}

func main() {
	r := &Row{cols: []string{"a", "bb"}}
	var v, w any
	r.Scan(&v, &v) // ERROR borrow "cannot borrow v as mutable more than once at a time"
	f := func() { fmt.Println(w) }
	r.Scan(&w) // ERROR borrow "cannot borrow w as mutable because it is also borrowed as shared"
	f()
	replaceHeld(&v)
	fmt.Println(v, w)
}
