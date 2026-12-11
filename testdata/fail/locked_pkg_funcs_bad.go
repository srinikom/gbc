package main

// docs/design/0074-globals-written-after-start.md decision 2: package
// functions that run with their caller holding a package-level mutex.
// A helper called outside a lock region, used as a value, started by go,
// deferred, locking its own mutex and writing from an RLock region are
// rejected (the directive's own errors: translate/fail/locked_pkg_bad.go).

import (
	"fmt"
	"sync"
)

var (
	nodeMu sync.Mutex
	ifname string
	nodeID [6]byte
)

func setNodeInterface(name string) bool {
	ifname = name
	nodeID[0] = 1
	return true
}

func SetNodeInterface(name string) bool {
	nodeMu.Lock()
	defer nodeMu.Unlock()
	return setNodeInterface(name)
}

func SetNodeID(id byte) {
	nodeMu.Lock()
	defer nodeMu.Unlock()
	ifname = "user"
	nodeID[0] = id
}

func Reset() {
	setNodeInterface("") // ERROR translate "setNodeInterface writes ifname, which nodeMu guards, and is called here without nodeMu held: lock nodeMu around the call"
}

var (
	stateMu sync.RWMutex
	state   int
)

//gbc:locked stateMu
func bump() { state++ }

//gbc:locked stateMu
func peek() int { return state }

func Bump() {
	stateMu.Lock()
	defer stateMu.Unlock()
	bump()
}

func Value() int {
	stateMu.RLock()
	defer stateMu.RUnlock()
	return peek()
}

func ReadBump() {
	stateMu.RLock()
	defer stateMu.RUnlock()
	bump() // ERROR translate "bump writes data stateMu guards, but stateMu is only read-locked here (RLock)"
}

func AsValue() func() {
	return bump // ERROR translate "bump runs with stateMu locked (//gbc:locked stateMu): call it directly with stateMu locked (not as a function value)"
}

func Async() {
	stateMu.Lock()
	defer stateMu.Unlock()
	go bump() // ERROR translate "bump runs with stateMu locked (//gbc:locked stateMu): a go or defer statement runs it"
}

func Deferred() {
	stateMu.Lock()
	defer stateMu.Unlock()
	defer bump() // ERROR translate "bump runs with stateMu locked (//gbc:locked stateMu): a go or defer statement runs it"
}

//gbc:locked stateMu
func relock() {
	stateMu.Lock() // ERROR translate "relock runs with stateMu locked (its callers hold it): locking it again deadlocks"
	state = 0
	stateMu.Unlock()
}

func Relock() {
	stateMu.Lock()
	defer stateMu.Unlock()
	relock()
}

func main() {
	SetNodeInterface("eth0")
	SetNodeID(2)
	Reset()
	Bump()
	fmt.Println(Value())
	ReadBump()
	_ = AsValue()
	Async()
	Deferred()
	Relock()
}
