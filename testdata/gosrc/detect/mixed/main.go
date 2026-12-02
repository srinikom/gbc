// A Go package with a GBC escape hatch: main.go and sum_go.go are what Go
// compiles; sum_gbc.go replaces sum_go.go for GBC (//go:build gbc). The
// package is Go; sum_gbc.go alone is GBC.
package main

import "fmt"

func main() { fmt.Println(sum([]int{1, 2, 3})) }
