package main

import (
	"fmt"

	"example.com/hookglobals/hooks"
)

func main() {
	hooks.SetExported(nil)
	hooks.SetLoop()
	hooks.SetClock(nil)
	hooks.SetCount(0)
	hooks.SetCapturing(1)
	hooks.Restore(nil)
	hooks.SetNoInit()
	hooks.SetA()
	hooks.SetLooping()
	fmt.Println(hooks.Now(), hooks.Ptr() != nil, hooks.Get() != nil, hooks.Stamp())
}
