package main

// //go:embed needs an import of "embed" in the same file (Go's rule;
// docs/design/0036-files-processes.md decision 3).

import "fmt"

//go:embed embed_data/a.txt
var s string // ERROR translate "go:embed only allowed in Go files that import \"embed\""

func main() { fmt.Println(s) }
