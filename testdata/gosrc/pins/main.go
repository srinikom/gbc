// Uses the pinned API of package stack (M48 T5).
package main

import (
	"fmt"

	"example.com/pins/stack"
)

func main() {
	st := &stack.Stack{}
	st.Push("a")
	st.Push("b")
	xs := []int{1, 2, 3}
	m := map[string]int{"x": 1, "y": 2}
	fmt.Println(st.Len(), st.Top(), stack.Total(xs), stack.Keys(m), xs, m)
}
