package main

// A shared borrowed result of an exported method (//gbc:result ref
// borrows(k), keys/keys.go) is checked as any shared borrow: writing
// through it, a mutable use of its key while it is held, and keeping it
// past its key are rejected. (testdata/pkgs/run/sharedresult is the
// accepted form.)

import (
	"fmt"

	"example.com/sharedresult/keys"
)

func write(k *keys.Key) {
	k.Public().N = 0 // ERROR mutability "cannot assign to temporary value, which is behind a shared reference"
}

func rotateWhileHeld(k *keys.Key) {
	p := k.Public()
	k.Rotate() // ERROR borrow "cannot borrow *k as mutable because it is also borrowed as shared"
	fmt.Println(keys.Describe(p))
}

func outlive(name string) {
	bob := keys.New("bob", 2)
	p := bob.Public()
	if name != "" {
		k := keys.New(name, 3)
		p = k.Public() // ERROR lifetime "k does not live long enough"
	}
	fmt.Println(p.N)
}

func main() {
	k := keys.New("alice", 5)
	write(k)
	rotateWhileHeld(k)
	outlive("eve")
}
