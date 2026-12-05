// Flag values (M41 T8, docs/design/0037-utility-packages.md amendment,
// decision 4): a flag.String result is a handle the flag set shares, read
// only as *p; a variable flag.StringVar binds becomes a handle too. Other
// uses would need the handle itself in GBC and are reported.
package main

import (
	"flag"
	"fmt"
)

type opts struct {
	name *string
}

func use(p *string) { fmt.Println(*p) }

func main() {
	p := flag.String("name", "x", "a name")
	o := opts{name: p} // CANNOT "p is a flag value"
	use(p)             // CANNOT "p is a flag value"
	q := p             // CANNOT "p is a flag value"
	*p += "!"          // CANNOT "write *p = *p + value"
	r := &*p           // CANNOT "the address of *p cannot be taken"

	var n string
	flag.StringVar(&n, "n", "", "n")
	m := &n  // CANNOT "the address of n cannot be taken"
	n += "?" // CANNOT "write n = n + value (flag.StringVar binds n)"

	var a, b int // CANNOT "declare a on its own: flag.IntVar binds it"
	flag.IntVar(&a, "a", 0, "a")
	flag.Parse()
	fmt.Println(o, q, r, m, *p, n, a, b)
}
