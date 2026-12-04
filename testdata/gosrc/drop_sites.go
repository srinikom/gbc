// //gbc:drop (M53 T2, proposal P3; docs/design/0040-go-source-mode.md
// "//gbc:drop"): a Drop method marked //gbc:drop is the destructor. It
// runs when the value is destroyed (end of scope, early return, panic
// unwinding), which Go never does, so the output differs from go run
// by the "drop" lines (TestDropSites compares with drop_sites.out).
package main

import "fmt"

type Conn struct {
	name string
}

//gbc:drop
func (c *Conn) Drop() { fmt.Println("drop", c.name) }

func open(name string) *Conn { return &Conn{name: name} }

func use(early bool) {
	c := open("use")
	if early {
		fmt.Println("early return")
		return
	}
	fmt.Println("using", c.name)
}

func boom() {
	defer func() { fmt.Println("recovered:", recover()) }()
	c := open("boom")
	fmt.Println("about to panic with", c.name)
	panic("bang")
}

func main() {
	a := open("a")
	use(false)
	use(true)
	boom()
	fmt.Println("main ends with", a.name)
}
