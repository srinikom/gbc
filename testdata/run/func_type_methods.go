// gocompat
package main

// Methods on a defined function type (pflag's funcValue, an
// http.HandlerFunc-style adapter): a method that calls the closure takes
// it mutably, one that does not borrows it shared
// (docs/design/0066-translator-corpus-gaps-3.md decision 6).

import (
	"errors"
	"fmt"
	"strings"
)

// Value is pflag's flag.Value.
type Value interface {
	Set(string) error
	Type() string
	String() string
}

type funcValue func(string) error

func (f funcValue) Set(s string) error { return f(s) }
func (f funcValue) Type() string       { return "func" }
func (f funcValue) String() string     { return "" }

// Handler and HandlerFunc are net/http's shape.
type Handler interface {
	Serve(path string) string
}

type HandlerFunc func(path string) string

func (f HandlerFunc) Serve(path string) string { return f(path) }

type HashReaderFunc func([]int64) ([]int, error)

func (f HashReaderFunc) ReadHashes(idx []int64) ([]int, error) { return f(idx) }

func set(v Value, args ...string) {
	for _, a := range args {
		fmt.Println(v.Type(), a, v.Set(a))
	}
}

func main() {
	calls := 0
	var v Value = funcValue(func(s string) error {
		calls++
		if s == "bad" {
			return errors.New("bad value " + fmt.Sprint(calls))
		}
		return nil
	})
	set(v, "a", "bad", "c")
	fmt.Printf("%q\n", v.String())

	var h Handler = HandlerFunc(func(p string) string { return strings.ToUpper(p) })
	fmt.Println(h.Serve("/index"))

	r := HashReaderFunc(func(x []int64) ([]int, error) { return []int{len(x)}, nil })
	fmt.Println(r.ReadHashes([]int64{1, 2, 3}))
}
