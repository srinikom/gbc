package main

// context handles move (docs/design/0035-time-timers-context.md
// decision 6): a context given to a goroutine, a child or a variable is
// gone; clone(ctx) adds a handle.

import (
	"context"
	"fmt"
)

func use(ctx context.Context) { fmt.Println(ctx.Err()) }

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go use(ctx)
	fmt.Println(ctx.Err()) // ERROR move "use of moved value: ctx"

	parent := context.Background()
	child := context.WithValue(parent, "k", "v")
	fmt.Println(parent.Err(), child.Err()) // ERROR move "use of moved value: parent"

	a := context.TODO()
	b := a
	fmt.Println(a.Err(), b.Err()) // ERROR move "use of moved value: a"
}
