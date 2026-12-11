//go:build gbc

package main

// What handle identity (docs/design/0073-borrowing-struct-shapes.md
// decision 5) leaves rejected: a handle compared with a borrowed
// reference, handles of different types or kinds, weak handles before
// their upgrade, and ordering.

type Doc struct{ words int }

type Other struct{ words int }

func withRef(r rc[Doc], d ref[Doc]) bool {
	return r == d // ERROR type "mismatched types rc[Doc] and ref[Doc]"
}

func main() {
	r := rc(Doc{1})
	o := rc(Other{1})
	a := arc(Doc{1})
	_ = r == o // ERROR type "mismatched types rc[Doc] and rc[Other]"
	_ = r == a // ERROR type "mismatched types rc[Doc] and arc[Doc]"
	w := weak(r)
	v := weak(r)
	_ = w == v // ERROR type "operator == not defined on w (type weak[Doc])"
	_ = r < r  // ERROR type "operator < not defined on r (type rc[Doc])"
	d := Doc{2}
	_ = withRef(clone(r), &d)
}
