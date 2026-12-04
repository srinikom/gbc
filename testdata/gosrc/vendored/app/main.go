// A program whose dependency is vendored (M50 T2): go.mod requires
// example.com/greet, which exists only under vendor/. gbc resolves it
// with go list (-mod=vendor by default when vendor/modules.txt exists)
// and prints what go run prints.
package main

import (
	"fmt"

	"example.com/greet"
)

func main() {
	var b greet.Book
	b.Add("lin")
	b.Add("ken")
	fmt.Println(b.Hello(), greet.Count([]string{"lin", "kenneth"}))
}
