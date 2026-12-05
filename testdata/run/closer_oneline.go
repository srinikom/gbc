// //gbc:closer on a struct type declared on one line: the hidden
// closed flag gets its own line in the lowered struct (it was appended
// after the last field without a separator, a syntax error). The
// resource left open by the early return is closed at the end of its
// scope; Go would leak it (the correct Go program closes it before
// returning and prints the same output).
package main

import "fmt"

type Conn struct{ name string }

//gbc:closer
func (c *Conn) Close() error {
	fmt.Println("close", c.name)
	return nil
}

func use(name string) {
	c := &Conn{name: name}
	if name == "early" {
		return
	}
	c.Close()
}

func main() {
	use("early")
	use("late")
}
