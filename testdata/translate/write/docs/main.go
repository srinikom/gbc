// gbc translate -w fixture (M48 T20, TestTranslateWriteIdempotent): the
// needed directives go above documented declarations in node.go (after a
// "//" line, as gofmt puts it) and above a statement here.
package main

import "fmt"

func main() {
	n := &Node{val: 1}
	m := n
	m.val = 2
	fmt.Println(n.val, m.val)

	inv := &Inventory{items: []int{1, 2}}
	*inv.At(1) += 10
	fmt.Println(inv.items)

	a := []int{1, 2, 3}
	b := a
	b[0] = 9
	fmt.Println(a, b)
}
