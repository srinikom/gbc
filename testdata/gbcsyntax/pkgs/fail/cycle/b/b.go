//go:build gbc

package b

import "example.com/cycle/a" // ERROR type "import cycle not allowed: example.com/cycle/a imports example.com/cycle/b imports example.com/cycle/a"

func G() { a.F() }
