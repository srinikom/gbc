package main

// Scan destinations (M80 T2, docs/design/0076-database-sql.md decision 1
// (A)): the list of a ...any parameter pinned //gbc:param dest=mut, and
// each element, are borrows lent for the call: storing the list in a
// field, copying it, returning it, ranging over its values, or storing,
// appending, sending, returning or keeping it in a package-level variable
// an element is rejected. See also
// scan_dest.go and scan_dest_types.go.

type Holder struct{ d []any }

var saved any

//gbc:param dest=mut
func global(dest ...any) {
	saved = dest[0] // ERROR translate "dest[...] is a borrow the caller lent for the call" // ERROR translate "package-level variable saved is modified after initialization"
}

//gbc:param dest=mut
func field(h *Holder, dest ...any) {
	h.d = dest // ERROR translate "dest is a list of borrows lent for the call (//gbc:param dest=mut, ...mut[any]): it cannot be stored, copied, returned or captured"
}

//gbc:param dest=mut
func copyList(dest ...any) int {
	x := dest // ERROR translate "dest is a list of borrows lent for the call"
	return len(x)
}

//gbc:param dest=mut
func ret(dest ...any) []any {
	return dest // ERROR translate "dest is a list of borrows lent for the call"
}

//gbc:param dest=mut
func values(dest ...any) int {
	n := 0
	for _, d := range dest { // ERROR translate "range over its indexes (for i := range dest) and use dest[i]"
		if d != nil {
			n++
		}
	}
	return n
}

//gbc:param dest=mut
func inSlice(dest ...any) []any {
	var keep []any
	keep = append(keep, dest[0]) // ERROR translate "dest[...] is a borrow the caller lent for the call (//gbc:param dest=mut, ...mut[any]): it cannot be stored, sent or returned"
	return keep
}

//gbc:param dest=mut
func send(c chan any, dest ...any) {
	c <- dest[0] // ERROR translate "dest[...] is a borrow the caller lent for the call"
}

//gbc:param dest=mut
func retElem(dest ...any) any {
	return dest[0] // ERROR translate "dest[...] is a borrow the caller lent for the call"
}

func main() {
	var a int
	var h Holder
	field(&h, &a)
	copyList(&a)
	ret(&a)
	values(&a)
	inSlice(&a)
	send(make(chan any, 1), &a)
	retElem(&a)
	global(&a)
}
