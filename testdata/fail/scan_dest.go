package main

// Scan destinations (M80 T2, docs/design/0076-database-sql.md decision 1
// (A)): a ...any parameter pinned //gbc:param dest=mut is GBC's
// ...mut[any], and each &x argument its own exclusive borrow: the same
// variable twice, a variable and its field, two elements of one slice
// conflict; in the callee an element reborrowed by a type switch cannot
// be used again while the reborrow lives, and an element cannot be
// replaced. What keeps the list or an
// element is in scan_dest_keep.go and scan_dest_types.go.

import "fmt"

type Row struct{ cols []string }

//gbc:param v=mut
func assign(v any, src string) {
	switch d := v.(type) {
	case *int:
		*d = len(src)
	}
}

//gbc:param dest=mut
func (r *Row) Scan(dest ...any) error {
	for i := range dest {
		assign(dest[i], r.cols[i])
	}
	return nil
}

//gbc:param dest=mut
func reborrow(dest ...any) {
	switch d := dest[0].(type) {
	case *int:
		assign(dest[0], "again") // ERROR borrow "cannot borrow *dest[_] as mutable more than once at a time"
		*d = 2
	}
}

//gbc:param dest=mut
func set(dest ...any) {
	var y int
	dest[0] = &y // ERROR mutability "cannot assign to dest[_]: the elements of a ...mut[any] list are the caller's borrows, lent for the call"
}

type User struct{ ID int }

func main() {
	r := &Row{cols: []string{"a", "bb"}}
	var a, b int
	var u User
	xs := []int{1, 2}
	r.Scan(&a, &a)         // ERROR borrow "cannot borrow a as mutable more than once at a time"
	r.Scan(&u, &u.ID)      // ERROR borrow "cannot borrow u.ID as mutable more than once at a time"
	r.Scan(&xs[0], &xs[1]) // ERROR borrow "cannot borrow xs[_] as mutable more than once at a time"
	r.Scan(&a, &b)         // ok: distinct variables
	reborrow(&a)
	set(&b)
	fmt.Println(a, b, u, xs)
}
