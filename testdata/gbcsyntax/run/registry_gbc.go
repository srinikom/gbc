//go:build gbc

package main

// Init-only registries (docs/design/0059-package-init-order.md decision
// 4): //gbc:registry globals written by registration functions during
// package initialization (init functions, a package-level initializer,
// a function only init calls) and read after main starts, also from
// goroutines. Registration never destroys a value (no Tag is dropped
// before exit); the leak check sees the registries freed at exit.

import (
	"fmt"
	"sort"
	"sync/atomic"
)

type Format struct {
	name  string
	magic string
	tag   Tag
}

type Tag struct{ n int }

func (t mut[Tag]) Drop() { drops.Add(1) }

var drops atomic.Int64

//gbc:registry
var formats []Format

//gbc:registry
var byName = map[string]int{}

//gbc:registry
var hashes = make([]int, 4)

func RegisterFormat(name string, magic string) {
	if _, dup := byName[name]; dup {
		panic("registry: duplicate format " + name)
	}
	byName[clone(name)] = len(formats)
	formats = append(formats, Format{name: name, magic: magic, tag: Tag{len(formats)}})
}

func RegisterHash(h int, size int) {
	if h < 0 || h >= len(hashes) {
		panic("registry: unknown hash")
	}
	hashes[h] = size
}

func registerBuiltins() {
	RegisterFormat("png", "\x89PNG")
	RegisterFormat("gif", "GIF8")
}

var registered = register3()

func register3() int {
	RegisterHash(3, 64)
	return 1
}

var early = make(chan string, 1)

func init() {
	// a goroutine started during initialization runs after main starts
	// (held until main): it may read the registries
	go func(out chan string) { out <- sniff("\xff\xd8\xff") }(clone(early))
	registerBuiltins()
	RegisterHash(1, 32)
}

func init() {
	RegisterFormat("jpeg", "\xff\xd8")
	RegisterHash(2, 20)
}

func sniff(data string) string {
	for i := range formats {
		f := &formats[i]
		if len(data) >= len(f.magic) && data[:len(f.magic)] == f.magic {
			return clone(f.name)
		}
	}
	return "unknown"
}

func main() {
	fmt.Println("formats", len(formats), "registered", registered, "early", <-early)
	var names []string
	for k := range byName {
		names = append(names, clone(*k))
	}
	sort.Strings(mut(names[:]))
	fmt.Println(names)
	results := make(chan string, 3)
	inputs := []string{"GIF89a", "\x89PNG\r\n", "BM"}
	for i := range inputs {
		go func(data string, out chan string) { out <- sniff(data) }(clone(inputs[i]), clone(results))
	}
	got := []string{<-results, <-results, <-results}
	sort.Strings(mut(got[:]))
	fmt.Println(got, drops.Load())
	fmt.Println(hashes[1], hashes[2], hashes[3], byName["jpeg"])
}

// Equivalent Go program (Go has no //gbc:registry; the same code runs,
// minus the GBC borrows):
//
//	func (t *Tag) Drop() { drops.Add(1) }
//	func RegisterFormat(name string, magic string) {
//		if _, dup := byName[name]; dup { panic(...) }
//		byName[name] = len(formats)
//		formats = append(formats, Format{name: name, magic: magic, tag: Tag{len(formats)}})
//	}
//	func sniff(data string) string {
//		for _, f := range formats { if strings.HasPrefix(data, f.magic) { return f.name } }
//		return "unknown"
//	}
//	init: go func(out chan string) { out <- sniff("\xff\xd8\xff") }(early)
//	main: names from range byName, sorted; three goroutines sending
//	sniff(data) on results, received and sorted. (In Go the goroutine
//	started in init may run before the last registration: GBC holds it
//	until main starts.)
