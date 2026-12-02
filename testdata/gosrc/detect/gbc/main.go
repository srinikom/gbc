// GBC syntax: detected as GBC (a mut receiver and clone used as GBC's
// builtin).
package main

import "fmt"

type Counter struct{ n int }

func (c mut[Counter]) Inc() { c.n++ }

func main() {
	var c Counter
	c.Inc()
	d := clone(c)
	fmt.Println(d.n)
}
