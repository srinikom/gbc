// //gbc:closer (M48 T15, docs/design/0040-go-source-mode.md Q3): Close
// is Resource's destructor. GBC calls it at the end of a scope unless the
// program did, and a hidden closed flag makes a second call do nothing.
// This program forgets Close (forgot, early, crash) and calls it twice
// (twice); TestCloser checks that GBC prints what
// testdata/gosrc/closer_correct.go, the same program closing each
// resource exactly once, prints under go run.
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
//
//gbc:closer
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
	r.Write("z")
	fmt.Println("in forgot")
}

func twice() {
	r := Open("twice")
	r.Close()
	r.Close()
	fmt.Println("after twice")
}

func early(skip bool) {
	r := Open("early")
	if skip {
		fmt.Println("returning early")
		return
	}
	r.Write("w")
	r.Close()
}

func crash() {
	r := Open("crash")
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
