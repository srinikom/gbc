// testdata/gosrc/mixed with a gbc twin whose modes differ from the
// ones inferred from its !gbc twin: reported once, at the Go
// declaration, with both signatures (counter_go.go).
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
}
