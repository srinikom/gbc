package main

// The parameter modes of a defined function type are inferred from the
// named functions assigned to it (docs/design/0072-translator-corpus-
// gaps-4.md decision 7f): when one of them writes a pointer parameter
// the others only read, their modes differ and the read-only one is
// rejected.

import "fmt"

type Version struct{ major, minor int }

type cfunc func(v *Version, c *Version) bool

var ops map[string]cfunc

func init() {
	ops = map[string]cfunc{
		"=": equal, // ERROR type "cannot use equal"
		"+": bump,
	}
}

func equal(v *Version, c *Version) bool { return *v == *c }

func bump(v *Version, c *Version) bool {
	v.minor++
	return v.major == c.major
}

func main() {
	v := &Version{1, 2}
	fmt.Println(ops["="](v, &Version{1, 2}), ops["+"](v, &Version{1, 0}), v.minor)
}
