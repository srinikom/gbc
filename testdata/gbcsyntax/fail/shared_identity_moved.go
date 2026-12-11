//go:build gbc

package main

// Handle identity (docs/design/0073-borrowing-struct-shapes.md decision
// 5) reads both handles in place; a handle that was moved cannot be
// compared afterwards.

type Doc struct{ words int }

func consume(r rc[Doc]) int { return r.words }

func main() {
	r := rc(Doc{1})
	s := clone(r)
	_ = consume(r)
	_ = r == s // ERROR move "use of moved value: r"
	_ = s == s
}
