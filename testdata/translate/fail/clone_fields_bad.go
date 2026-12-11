// //gbc:clone on a field or a type (M97 T1, docs/design/0073-borrowing-
// struct-shapes.md decision 2): a marked field must be a slice whose
// elements copy exactly and own nothing; a marked type needs such a
// field.
package main

import "fmt"

type T struct {
	kids  []*T     //gbc:clone // CANNOT "//gbc:clone: T.kids holds *T elements; a copy would not share them as Go does"
	n     int      //gbc:clone // CANNOT "//gbc:clone: T.n is not a slice; the directive copies the slices stored into a slice field"
	names [][]byte //gbc:clone // CANNOT "//gbc:clone: T.names holds []byte elements; a copy would not share them as Go does"
}

//gbc:clone // CANNOT "//gbc:clone: V has no slice field whose elements copy exactly"
type V struct {
	n    int
	kids []*V
}

func main() {
	t := T{n: 1}
	v := V{n: 2}
	fmt.Println(t.n, len(t.kids), len(t.names), v.n, len(v.kids))
}
