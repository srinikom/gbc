// //gbc:locked on an exported package function (docs/design/0074-
// globals-written-after-start.md decision 2): callers in other packages
// cannot pass the guard.
package main

import "sync"

var (
	stateMu sync.Mutex
	state   int
)

func Bump() {
	stateMu.Lock()
	defer stateMu.Unlock()
	state++
}

//gbc:locked stateMu // CANNOT "//gbc:locked: an exported function cannot be called with the guard from another package"
func Exported() {}

func main() {
	Bump()
	Exported()
}
