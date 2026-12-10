package main

// What a Scan destination's case *any stores (M80 T2,
// docs/design/0076-database-sql.md decision 1 (A), "lend the slot"):
// only owned values; a view of a parameter or a pointer to a local is
// rejected, and a *any field keeps its error. The borrow checker's
// rejections are in scan_dest_slot.go.

//gbc:param v=mut b=view
func assignView(v any, b []byte) {
	switch d := v.(type) {
	case *any:
		*d = b // ERROR type "cannot use b (type view[uint8]) as type any in assignment; a sub-slice borrows its slice in GBC"
	}
}

//gbc:param v=mut
func assignPtr(v any, s string) {
	switch d := v.(type) {
	case *any:
		*d = &s // ERROR type "an owned interface value cannot be made from a reference"
	}
}

type Keeper struct {
	slot *any // ERROR unsupported "pointer to interface type any is not supported: an interface value already owns its dynamic value"
}

func main() {
	var v any
	assignView(&v, []byte("x"))
	assignPtr(&v, "y")
}
