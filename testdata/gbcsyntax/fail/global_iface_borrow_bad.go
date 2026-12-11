//go:build gbc

package main

// docs/design/0074-globals-written-after-start.md decision 3 (B): owned
// interface values nested in a global's type are accepted; a borrowed
// interface in a global stays rejected, and a bare interface global
// still needs a concrete initializer (0013).

import "io"

func pick() io.Writer { return nil }

var cur mutex[ref[io.Reader]] // ERROR unsupported "reference types (ref/mut/view/mutview/func) and borrowing structs cannot be stored in a mutex"

var refs []ref[io.Reader] // ERROR send "package-level variable refs has type []ref[io.Reader], which goroutines cannot share: it holds a borrowed interface" // ERROR unsupported "cannot be stored in a slice or array"

var out io.Writer = pick() // ERROR send "package-level variable out of interface type io.Writer must be initialized from a concrete value"

func main() {}
