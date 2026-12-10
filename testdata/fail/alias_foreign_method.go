package main

// A method declared on an alias of another package's type keeps Go's
// error (docs/design/0072-translator-corpus-gaps-4.md decision 6): an
// alias names its target, whose methods belong to its own package.

import (
	"fmt"
	"time"
)

type Wait = time.Duration

func (w Wait) Twice() Wait { return 2 * w } // ERROR type "cannot define new methods on non-local type"

func main() {
	var w Wait = time.Second
	fmt.Println(w)
}
