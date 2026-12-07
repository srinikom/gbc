package main

// crypto/rand's Int and Prime take and return *big.Int; they are not
// provided until M73 T5 (M72 T5, docs/design/0062-crypto-primitives.md
// decision 5): a program using them is rejected at the call.

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

func main() {
	n, err := rand.Int(rand.Reader, big.NewInt(100)) // ERROR unsupported "rand.Int is not provided by GBC's package crypto/rand"
	fmt.Println(n, err)
}
