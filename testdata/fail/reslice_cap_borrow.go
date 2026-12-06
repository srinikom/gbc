// An in-place resize (docs/design/0066-translator-corpus-gaps-3.md
// decision 1) writes the slice itself: it is rejected while a view of
// the slice is still used, as an append is.
package main

import "fmt"

func main() {
	buf := make([]byte, 2, 8)
	head := buf[:1]
	buf = buf[:cap(buf)] // ERROR borrow "cannot assign to buf because it is borrowed"
	fmt.Println(head, len(buf))
}
