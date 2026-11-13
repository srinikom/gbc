// gocompat
// exit: 2
// stderr: integer divide by zero
package main

import "fmt"

func div(a, b int) int { return a / b }

func main() {
	fmt.Println(div(7, 2))
	fmt.Println(div(1, 0))
}
