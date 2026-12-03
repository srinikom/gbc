// A GBC program in two files: main.go calls pick (pick.go), whose index
// panics (TestLineDirectives).
package main

import "fmt"

func main() {
	fmt.Println(pick(3, 1))
	fmt.Println(pick(3, 5))
}
