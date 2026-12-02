// Plain Go: detected as Go. Names that GBC predeclares (view, clone) are
// ordinary Go identifiers here: a field, a local and a package function.
package main

import "fmt"

type Window struct{ view []int }

func clone(xs []int) []int { return append([]int(nil), xs...) }

func main() {
	w := Window{view: []int{1, 2}}
	view := clone(w.view)
	fmt.Println(len(view))
}
