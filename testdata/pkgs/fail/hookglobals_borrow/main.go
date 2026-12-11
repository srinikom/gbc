package main

import (
	"fmt"

	"example.com/hookglobals_borrow/hooks"
)

func main() {
	hooks.SetClock(nil)
	fmt.Println(hooks.Get() != nil, hooks.First())
	hooks.SetNames(nil)
}
