// gocompat
package main

// A shared borrowed result of an exported method (//gbc:result ref
// borrows(k), keys/keys.go): several shared uses of the key at once,
// through the interface too; the key is changed once the borrow ends.
// Early return and a recovered panic while the borrow is held.
// (testdata/pkgs/fail/sharedresult holds the rejected uses.)

import (
	"errors"
	"fmt"

	"example.com/sharedresult/keys"
)

func self(x keys.Exchanger) int {
	return x.Agree(x.Public())
}

func check(k *keys.Key, limit int) error {
	p := k.Public()
	if p.N > limit {
		return errors.New("too big: " + keys.Describe(p)) // early exit holding p
	}
	fmt.Println("ok", keys.Describe(p), k.Agree(p))
	return nil
}

func mustSmall(k *keys.Key) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered: %v", r)
		}
	}()
	p := k.Public()
	if p.N > 50 {
		panic("big " + keys.Describe(p))
	}
	return nil
}

func main() {
	alice := keys.New("alice", 5)
	bob := keys.New("bob", 9)
	fmt.Println(alice.Agree(alice.Public()))      // k.Agree(k.Public())
	fmt.Println(alice.Agree(bob.Public()), bob.Agree(alice.Public()))
	p, q := alice.Public(), alice.Public() // two shared borrows at once
	fmt.Println(keys.Describe(p), keys.Describe(q), alice.Agree(p))
	alice.Rotate() // the borrows have ended
	fmt.Println(keys.Describe(alice.Public()))
	var x keys.Exchanger = keys.New("dave", 4)
	fmt.Println(self(x), x.Public().Name)
	fmt.Println(check(alice, 100), check(bob, 10))
	fmt.Println(mustSmall(alice), mustSmall(keys.New("carol", 8)))
}
