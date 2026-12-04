// A Go package with a GBC escape hatch (M47 T5): the type and main are
// Go; Counter's methods are written twice, in GBC syntax for gbc
// (counter_gbc.go, //go:build gbc) and in Go for the go command
// (counter_go.go, //go:build !gbc). Both compilers print the same.
package main

import "fmt"

type Counter struct {
	n     int
	names []string
}

func main() {
	c := Counter{}
	c.Add("alpha")
	c.Add("beta")
	fmt.Println(c.Total(), c.Longest())
	fmt.Println(pack([]int{1, 2}) != nil)
}

// pack boxes xs (counter_go.go's wrap needs the same helper).
func pack(xs []int) any { return xs }
