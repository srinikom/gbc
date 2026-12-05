//go:build gbc

package main

// Go's internal-import rule in GBC syntax (M67): an internal package's
// parent tree is the library's, never the user's.

import (
	"crypto/internal/fips140" // ERROR type "use of internal package crypto/internal/fips140 not allowed"
	"fmt"
	"internal/godebug" // ERROR type "use of internal package internal/godebug not allowed"
)

func main() {
	fmt.Println(fips140.Enabled, godebug.New(&"panicnil").Value())
}
