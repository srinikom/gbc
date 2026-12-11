// //gbc:locked on package functions (docs/design/0074-globals-written-
// after-start.md decision 2): the mutex is a package-level sync.Mutex or
// sync.RWMutex of the function's own package that some code locks
// (exported functions: locked_pkg_exported_bad.go).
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

//gbc:locked sync.mu // CANNOT "//gbc:locked sync.mu: sync.mu is not a sync.Mutex or sync.RWMutex package-level variable of this package"
func other() {}

//gbc:locked unusedMu // CANNOT "//gbc:locked unusedMu: unusedMu is never locked, so no caller can hold it"
func unused() {}

var unusedMu sync.Mutex

func main() {
	Bump()
	other()
	unused()
}
