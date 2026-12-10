//go:build gbc

package main

// slices.Delete and slices.Insert (docs/design/0072-translator-corpus-
// gaps-4.md decision 12 (B)) are in-place statements on an owned slice:
// the same variable or field on both sides, never a view, never as a
// value; a spread copies, so its elements must be Copy. Re-slicing an
// owned slice of owning elements stays a view (a truncation is
// slices.Delete(s, hi, len(s)); growing is never possible) (type errors;
// slices_inplace.go has the borrow errors).

import (
	"fmt"
	"slices"
)

type Tag struct{ name string }

func main() {
	s := []Tag{{"a"}, {"b"}, {"c"}}
	r := []Tag{{"r"}}
	r = slices.Delete(s, 0, 1)               // ERROR type "slices.Delete changes a slice in place in GBC: use it as s = slices.Delete(s, ...), with the same slice on both sides"
	_ = slices.Insert(s, 0, Tag{"x"})        // ERROR type "slices.Insert changes a slice in place in GBC: use it as s = slices.Insert(s, ...), with the same slice on both sides"
	fmt.Println(len(slices.Delete(s, 0, 1))) // ERROR type "slices.Delete changes a slice in place in GBC"
	var w view[Tag] = s[:]
	w = slices.Delete(w, 0, 1) // ERROR type "slices.Delete changes an owned slice in place: w has type view[Tag]"
	u := []Tag{{"u"}}
	s = slices.Insert(s, 0, u...) // ERROR move "slices.Insert(s, i, u...) copies the elements, but Tag is not copyable; insert them as separate arguments (moving each)"
	s = slices.Delete(s, 1, 0, 3) // ERROR type "wrong number of arguments to slices.Delete (have 4, want 3)"
	s = slices.Insert(s)          // ERROR type "wrong number of arguments to slices.Insert (have 1, want 2)"
	s = slices.Delete(s, "a", 1)  // ERROR type "invalid index"
	s = slices.Insert(s, 0, "x")  // ERROR type "(untyped string) as Tag value"
	s = s[:cap(s)]                // ERROR type "cannot use s[:cap(...)] (type view[Tag]) as type []Tag"
	s = s[:1]                     // ERROR type "cannot use s[:1] (type view[Tag]) as type []Tag"
	fmt.Println(len(r), len(w), len(u))
}
