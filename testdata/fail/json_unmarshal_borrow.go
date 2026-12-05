package main

// json.Unmarshal(data, &x) lends x mutably for the call
// (docs/design/0038-type-descriptors.md, amendment A3; M42 T5): no other
// borrow of x may be in use across it.

import (
	"encoding/json"
	"fmt"
)

type T struct {
	Name string
	Tags []string
}

func main() {
	var t T
	name := &t.Name
	err := json.Unmarshal([]byte(`{"Name": "x"}`), &t) // ERROR borrow "as mutable because it is also borrowed as shared"
	fmt.Println(*name, err)

	var u T
	tags := u.Tags[:]
	err = json.Unmarshal([]byte(`{"Tags": ["a"]}`), &u) // ERROR borrow "as mutable because it is also borrowed as shared"
	fmt.Println(len(tags), err)
}
