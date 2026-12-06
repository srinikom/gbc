package main

// crypto/rand's Int and Prime take and return *big.Int; GBC has no
// math/big yet (M73), so they are not provided (M72 T5,
// docs/design/0062-crypto-primitives.md decision 5): a program using them
// is rejected at its math/big import and at the call.

import (
	"crypto/rand"
	"fmt"
	"math/big" // ERROR unsupported "cannot find package \"math/big\": it is neither in module gbc nor a GBC standard-library package"
)

func main() {
	n, err := rand.Int(rand.Reader, big.NewInt(100)) // ERROR unsupported "rand.Int is not provided by GBC's package crypto/rand"
	fmt.Println(n, err)
}
