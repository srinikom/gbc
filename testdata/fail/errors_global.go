package main

// Package-level variables are read-only after initialization
// (docs/design/0014-stdlib.md). In Go input the translator reports the
// assignment itself, which stops the translation before GBC's checks
// (split from errors.go, M53 T6).

import "errors"

var ErrA = errors.New("a")

func main() {
	ErrA = errors.New("b") // ERROR translate "package-level variable ErrA is modified after initialization; GBC globals are read-only"
	x := ErrA              // a sentinel: a copy
	_ = x
}
