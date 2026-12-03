// testdata/gosrc/mixed with a gbc twin whose modes differ from the
// ones inferred from its !gbc twin: rejected at the Go call sites.
package main

import "fmt"

type Counter struct {
	n     int
	names []string
}

func main() {
	c := Counter{}
	c.Add("alpha") // CANNOT "cannot use &\"alpha\" (type ref[string]) as type string in argument to Counter.Add"
	c.Add("beta")  // CANNOT "cannot use &\"beta\""
	fmt.Println(c.Total(), c.Longest())
}
