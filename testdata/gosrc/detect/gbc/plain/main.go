//go:build gbc

// A gbc-tagged file that uses no GBC-only name, given by name: it is GBC
// (maintenance, 2026-12-04; it was detected as Go and checked against
// itself as its own twin).
package main

import "fmt"

func show(s string) { fmt.Println(s) }

func main() { show("hi") }
