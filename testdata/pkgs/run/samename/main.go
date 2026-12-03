// gocompat
package main

// Packages whose names (util, p) or mangled paths (a/b_c, a_b/c) used to
// coincide, declaring the same names: their C names, closure
// environments, trampolines, goroutine spawns and generic instances
// (coll.Box[util.T] for each util.T) must stay apart (maintenance
// 2026-12-02; M51 T2, docs/design/0041-c-package-tree.md decision 3).

import (
	"fmt"

	p1 "example.com/samename/a/b_c"
	p2 "example.com/samename/a_b/c"
	"example.com/samename/coll"
	xu "example.com/samename/x/util"
	yu "example.com/samename/y/util"
)

func main() {
	fmt.Println(xu.Run(), yu.Run())
	fmt.Println(xu.Spawn(), yu.Spawn())
	fx, fy := xu.Name, yu.Name
	fmt.Println(fx(), fy())
	cx, cy := xu.Counter(), yu.Counter()
	cx()
	fmt.Println(cx(), cy(), cy())
	fmt.Println(p1.New(2).Get(), p2.New(2).Get(), p1.Count+p2.Count)
	bx, by := coll.Wrap(xu.T{N: 7}), coll.Wrap(yu.T{A: "p", B: "q", C: "r"})
	fmt.Println(bx.V.N, by.V.A+by.V.B+by.V.C)
}
