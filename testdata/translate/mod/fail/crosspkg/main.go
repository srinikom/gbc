package main

import (
	"fmt"

	"example.com/crosspkg/store"
)

func main() {
	var s store.Store
	names := []string{"ada", "bob"}
	s.Keep(names)
	fmt.Println(s.Len(), names) // CANNOT "names is used after it was moved"
	x, y := store.Dup([]int{1, 2})
	fmt.Println(x, y)
}
