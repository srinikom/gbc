// A program whose go.mod requires another module, replaced by a local
// directory (M50 T1): gbc resolves example.com/greet and its package
// example.com/greet/words with go list, translates them with the main
// module, and prints what go run prints.
package main

import (
	"fmt"

	"example.com/greet"
)

func main() {
	names := []string{"ada", "grace"}
	var b greet.Book
	for _, n := range names {
		b.Add(n)
	}
	fmt.Println(b.Hello())
	fmt.Println(greet.Count(names), len(names))
}
