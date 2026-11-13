// exit: 2
// stderr: assignment to entry in nil map
package main

import "fmt"

func main() {
	var m map[string]int
	fmt.Println(m["a"], len(m))
	m["a"]++
	fmt.Println("unreachable")
}
