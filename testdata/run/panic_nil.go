// exit: 2
// stderr: invalid memory address or nil pointer dereference
package main

import "fmt"

type T struct{ V int }

func main() {
	var p *T
	fmt.Println("before")
	fmt.Println(p.V)
}
