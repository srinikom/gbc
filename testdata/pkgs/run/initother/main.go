// gocompat
package main

// docs/design/0074-globals-written-after-start.md decision 7: 0055's
// "no other initializer reads the variable" counts only the variable's
// own package. Package tables fills its tables in init functions;
// package main's global initializer stores a named function that reads
// them (cobra's RunE shape). Go runs every init of tables before main's
// initializers, so they cannot see a partial table.

import (
	"fmt"

	"example.com/initother/tables"
)

// cobra's Command{RunE: run}, reduced to the function value (a struct
// literal holding one is not a plain code pointer: M105)
var runE func(args []string) error = run

func run(args []string) error {
	for _, a := range args {
		fmt.Println(a, tables.Kind(a), tables.LongTag(a), tables.ShortTag(tables.LongTag(a)), tables.Resolve(a))
	}
	return nil
}

func main() {
	if err := runE([]string{"!!str", "-1", "7", "!!bool", "x", "true"}); err != nil {
		fmt.Println(err)
	}
}
