// gocompat
package main

// Exported fields and methods promoted through an unexported embedded
// field of another package's type, directly and through an interface
// (maintenance fix: GBC rejected them; Go accepts them).

import (
	"fmt"

	"example.com/embedpromote/lib"
)

func logTo(l lib.Logger, s string) { l.Log(s) }

func main() {
	t := lib.NewT("t")
	t.Log("hello")
	logTo(&t, "via interface")
	t.Count += 10
	b := lib.NewB("b", 3)
	b.Log("bench")
	fmt.Println(t.Name(), t.Logs(), t.Count, t.Sub)
	fmt.Println(b.Name(), b.Logs(), b.Count, b.N)
}
