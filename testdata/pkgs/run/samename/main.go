// gocompat
package main

// Two packages with the same name (util) and the same function names:
// their C names, closure environments, trampolines and goroutine spawns
// must stay apart. Before the fix, y/util's closures used x/util's
// environment layout (a silent miscompile) because helper names were
// qualified by package name, not path.

import (
	"fmt"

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
}
