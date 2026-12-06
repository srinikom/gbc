//go:build gbc

package main

// Type rules for package-level variables (docs/design/0013-packages.md):
// they must be shareable between goroutines (Sync), hold no borrows and no
// closures (function values must be named functions or capture-free
// literals, never nil: the M91 amendment), and interface values must come from known-shareable values.

import (
	"errors"
	"fmt"
	"sync"
)

type Holder struct{ s string }

func (h ref[Holder]) Error() string { return clone(h.s) }

func mkErr() error { return &Holder{"x"} }

var Index = map[string]int{}
var Shared = rc(1)                       // ERROR send "package-level variable Shared has type rc[int], which goroutines cannot share: rc handles are not thread-safe"
var Flag cell[bool]                      // ERROR send "package-level variable Flag has type cell[bool], which goroutines cannot share: it contains a cell[bool]"
var Nested struct{ c []rc[int] }         // ERROR send "package-level variable Nested has type struct{c []rc[int]}"
var Callback func()                      // ERROR unsupported "package-level variable Callback has a function type"
var Owning *func()                       // ERROR unsupported "package-level variable Owning has a function type"
var E1 error = &Holder{"ok"}             // fine: a concrete, shareable value
var E2 = mkErr()                         // ERROR send "package-level variable E2 of interface type error must be initialized from a concrete value"
var E3 = errors.New("fine")              // fine: errors.New values are shareable
var E4 error                             // fine: nil
var Anys []any                           // ERROR send "package-level variable Anys of type []any holds interface values"
var Ref ref[int]                         // ERROR lifetime "package-level variable Ref cannot hold a borrow"
var v, ok = Index["x"]                   // ERROR unsupported "comma-ok form in a package-level variable declaration"
var Wait sync.WaitGroup                  // ERROR type "sync.WaitGroup can only be declared as a local variable"
var Undef nosuch.T                       // ERROR type "undefined: nosuch"
var Untyped = nil                        // ERROR type "use of untyped nil"
var NoZero Guarded                       // ERROR type "package-level variable NoZero of type Guarded needs an initializer"
var init = 1                             // ERROR type "cannot declare init - must be func"

type Guarded struct{ n int }

func (g mut[Guarded]) Drop() {}

func init(x int) {} // ERROR type "func init must have no arguments and no return values"

func main() {
	init() // ERROR type "undefined: init"
	fmt.Println(E1, E3, E4, v, ok)
}
