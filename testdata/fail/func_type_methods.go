// A method of a defined function type that calls the closure takes it
// mutably (docs/design/0066-translator-corpus-gaps-3.md decision 6), so
// it cannot implement an interface whose method is shared (error's
// Error).
package main

import "fmt"

type errFunc func() string

func (f errFunc) Error() string { return f() }

func main() {
	n := 0
	var err error = errFunc(func() string { n++; return fmt.Sprint("failure ", n) }) // ERROR type "errFunc does not implement error"
	fmt.Println(err)
}
