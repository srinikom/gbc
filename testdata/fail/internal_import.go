package main

// Go's internal-import rule for the standard library (M67, 0014
// amendment of 2026-12-05): user code may not import an internal
// package, whether GBC's library provides it or not.

import (
	"fmt"
	"internal/abi"       // ERROR type "use of internal package internal/abi not allowed"
	"internal/byteorder" // ERROR type "use of internal package internal/byteorder not allowed"
)

func main() {
	fmt.Println(byteorder.BEUint16([]byte{1, 2}), abi.FuncFlagTopFrame)
}
