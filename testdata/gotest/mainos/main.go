// A package main that declares os, a name the test runner (in the same
// package) imports: the runner must not clash with it
// (testdata/gosrc/constraints has the same function).
package main

import "fmt"

func os() string { return "linux" }

func main() { fmt.Println(os()) }
