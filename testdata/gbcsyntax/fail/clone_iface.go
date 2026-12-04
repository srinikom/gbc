//go:build gbc

package main

// Cloneable interfaces (docs/design/0039-cloneable-interfaces.md): only
// cloneable types implement an interface that embeds cloneable, only such
// interfaces can be cloned, and cloneable is only an embedded element.

import (
	"errors"
	"os"
)

type Shape interface {
	cloneable
	Area() float64
}

type Plain interface{ Area() float64 }

type File struct{ f *os.File }

func (q ref[File]) Area() float64 { return 0 }

type Fn struct{ f *func() int }

func (q ref[Fn]) Area() float64 { return 0 }

func toShape(p Plain) Shape {
	return p // ERROR type "Plain is not cloneable"
}

func generic[T Shape](x T) {}

func borrowed(r ref[File]) {
	var s ref[Shape] = r // ERROR type "File is not cloneable: os.File has a Drop method"
	_ = s
}

func main() {
	var s Shape = &File{nil}                    // ERROR type "File does not implement Shape (File is not cloneable: os.File has a Drop method)"
	var t Shape = &Fn{&func() int { return 1 }} // ERROR type "Fn is not cloneable: it holds a func value"
	_, _ = s, t

	e := errors.New("x")
	_ = clone(e) // ERROR type "cannot clone value of interface type error"
	var p Plain = &File{nil}
	_ = clone(p) // ERROR type "cannot clone value of interface type Plain"

	var c cloneable // ERROR type "cannot use cloneable here: it can only be embedded in an interface type"
	_ = c
	generic(File{nil}) // ERROR type "File does not satisfy Shape"
}

func g[T cloneable](x T) {} // ERROR type "cannot use cloneable here"
