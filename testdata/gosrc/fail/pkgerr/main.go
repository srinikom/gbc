// Go code GBC rejects inside an imported package (M47 T6): the error
// names the Go file and line in store/, not the lowered text.
package main

import (
	"fmt"

	"pkgerr/store"
)

func main() {
	s := store.New()
	s.Put("a", []int{1, 2})
	fmt.Println(s.Len())
}
