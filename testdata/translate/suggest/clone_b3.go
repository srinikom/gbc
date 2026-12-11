// B3: a borrowing struct in a slice (yaml.v3), M96 repro
// (progress/M96-corpus-triage.md): the struct borrows only through one
// slice field of copyable elements, so every rejection suggests
// //gbc:clone above that field (M97 T2, docs/design/0073-borrowing-
// struct-shapes.md decision 3); TestCloneFieldSuggestions applies it
// with gbc translate -w and runs the program against go run.
package main

import "fmt"

type event struct {
	value []byte
}

func (e *event) set(input []byte) { e.value = input[5:] }

type parser struct {
	events []event // CANNOT "add //gbc:clone above field event.value (line 12) to own copies of the slices stored into it"
}

func main() {
	var p parser
	var e event
	e.set([]byte("key: value"))
	p.events = append(p.events, e)
	fmt.Println(len(p.events), string(p.events[0].value)) // 1 value
}
