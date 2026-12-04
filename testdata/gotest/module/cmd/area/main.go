// Command area prints a rectangle's area: a package main with tests.
package main

import "fmt"

func area(w, h int) int { return w * h }

func main() {
	fmt.Println(area(2, 3))
}
