package main

// uintptr is an unsigned integer type (docs/design/0072-translator-
// corpus-gaps-4.md decision 6); converting a pointer to it still needs
// package unsafe, which GBC does not provide (0064).

import (
	"fmt"
	"unsafe"
)

func main() {
	x := 1
	var u uintptr = 7
	u += uintptr(unsafe.Pointer(&x)) // ERROR translate "main uses package unsafe (unsafe.Pointer), which GBC does not support: no unchecked pointer operations in safe code"
	fmt.Println(u > 7)
}
