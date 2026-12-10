package main

// docs/design/0072-translator-corpus-gaps-4.md decision 2: the clone of
// a global in another global's initializer relies on both being
// read-only (0013); a write to the global after initialization keeps
// 0013's error.

import (
	"fmt"
	"math/big"
)

var BigByte = big.NewInt(1)

var tab = map[string]*big.Int{"b": BigByte}

func main() {
	BigByte.SetInt64(3) // ERROR translate "package-level variable BigByte is modified after initialization; GBC globals are read-only"
	fmt.Println(tab["b"])
}
