//go:build gbc

package main

// json.Unmarshal(data view[byte], v mut[any]) error
// (docs/design/0038-type-descriptors.md, decision 4 rejected example;
// M42 T5): the target is borrowed exclusively, so a shared borrow or an
// owned value is not a target.

import (
	"encoding/json"
	"fmt"
)

type R struct {
	Fruits []string
}

func main() {
	b := []byte(`{"Fruits": ["apple"]}`)
	var r2 R
	err := json.Unmarshal(b[:], &r2) // ERROR mutability "as mut[any]; borrow mutably with mut(...)"
	fmt.Println(err, r2.Fruits)

	var r3 R
	err = json.Unmarshal(b[:], r3) // ERROR type "mut[any]"
	fmt.Println(err)
}
