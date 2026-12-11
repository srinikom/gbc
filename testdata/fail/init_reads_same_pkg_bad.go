package main

// docs/design/0074-globals-written-after-start.md decision 7: 0055
// decision 4's "no other initializer reads the variable" still holds
// within the variable's own package (another package's initializers
// run after its init functions: pkgs/run/initother).

import "fmt"

var table = make(map[string]int)

func init() {
	table["a"] = 1 // ERROR translate "package-level variable table is modified after initialization; GBC globals are read-only, and its one-time initialization cannot be proved: the initializer of cmd"
}

func lookup(k string) int { return table[k] }

type Command struct{ Run func(string) int }

var cmd = &Command{Run: lookup}

func main() { fmt.Println(cmd.Run("a")) }
