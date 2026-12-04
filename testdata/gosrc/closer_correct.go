// The correct Go twin of closer/main.go (M48 T15): every resource is
// closed exactly once, with defer where the original forgets Close.
package main

import (
	"errors"
	"fmt"
)

type Resource struct {
	name string
	log  []string
}

func Open(name string) *Resource {
	fmt.Println("open", name)
	return &Resource{name: name}
}

func (r *Resource) Write(s string) { r.log = append(r.log, s) }

// Close flushes the log.

func (r *Resource) Close() error {
	fmt.Println("close", r.name, len(r.log))
	if len(r.log) == 0 {
		return errors.New("empty")
	}
	return nil
}

func explicit() {
	r := Open("explicit")
	r.Write("x")
	if err := r.Close(); err != nil {
		fmt.Println("error:", err)
	}
	fmt.Println("after explicit")
}

func deferred() {
	r := Open("deferred")
	defer r.Close()
	r.Write("y")
	fmt.Println("in deferred")
}

func forgot() {
	r := Open("forgot")
	defer r.Close()
	r.Write("z")
	fmt.Println("in forgot")
}

func twice() {
	r := Open("twice")
	r.Close()
	fmt.Println("after twice")
}

func early(skip bool) {
	r := Open("early")
	defer r.Close()
	if skip {
		fmt.Println("returning early")
		return
	}
	r.Write("w")
}

func crash() {
	r := Open("crash")
	defer r.Close()
	r.Write("v")
	panic("boom")
}

func main() {
	explicit()
	deferred()
	forgot()
	twice()
	early(true)
	func() {
		defer func() { fmt.Println("recovered:", recover()) }()
		crash()
	}()
	fmt.Println("done")
}
