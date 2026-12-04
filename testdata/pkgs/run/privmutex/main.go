// gocompat
package main

import (
	"fmt"

	"example.com/privmutex/lib"
)

func main() {
	n := lib.New()
	a := n.Next()
	b := n.Next()
	fmt.Println(a, b)
}
