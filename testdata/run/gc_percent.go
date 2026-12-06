package main

// runtime/debug.SetGCPercent in GBC (M85, 0064 decision 4): it ignores
// its argument and returns -1, Go's value for "collection disabled",
// because GBC never runs a collector. Not gocompat: Go prints the
// previous setting: 100, 10, -1 and false (with GOGC unset).

import (
	"fmt"
	"runtime/debug"
)

func main() {
	fmt.Println(debug.SetGCPercent(10))
	fmt.Println(debug.SetGCPercent(-1))
	fmt.Println(debug.SetGCPercent(100))
	fmt.Println(debug.SetGCPercent(100) < 0)
}
