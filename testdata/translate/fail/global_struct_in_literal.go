package main

import "fmt"

// A package-level struct holding a string, copied into a composite
// literal (M75 T1, found porting net/netip): the translator reports the
// package-level variable. Before, its repair took the literal's type
// name for the moved place and produced unparsable output
// (clone(Addr){z: z6}: "expected ';', found '{'").

type detail struct {
	valid bool
	zone  string
}

type Addr struct {
	hi uint64
	z  detail
}

var z6 = detail{valid: true}

func mk() Addr {
	return Addr{z: z6} // CANNOT "cannot move out of package-level variable z6"
}

func main() {
	fmt.Println(mk().z.valid)
}
