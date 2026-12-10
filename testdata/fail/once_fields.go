package main

// Once-guarded fields (docs/design/0072-translator-corpus-gaps-4.md
// decision 1b): the fields a Once field's Do functions write are set
// only there (or by the literal that builds the value) and read only
// after a Do on the same variable. Rejected: a write outside Do after
// construction, a read of a field the constructor set before any Do, a
// read held across the Do that sets it, Do called again from its own
// function (directly or through a method; Go deadlocks), and a
// goroutine started in a Do function.

import (
	"fmt"
	"regexp"
	"sync"
)

type Regexp struct {
	str  string
	once sync.Once
	rx   *regexp.Regexp
}

func (r *Regexp) re() *regexp.Regexp {
	r.once.Do(r.build)
	return r.rx
}

func (r *Regexp) build() {
	r.rx = regexp.MustCompile(r.str)
	r.str = ""
}

func New(str string) *Regexp { return &Regexp{str: str} }

func (r *Regexp) Reset() {
	r.rx = nil // ERROR translate "r.rx is set once by r.once.Do: it cannot be changed outside the function passed to Do (or the composite literal that builds the value)"
}

func (r *Regexp) Pattern() string {
	return r.str // ERROR translate "r.str is set once by r.once.Do: read it only after r.once.Do(...) (or a method that starts with it) on the same variable"
}

func (r *Regexp) Early() bool {
	rx := r.rx // ERROR translate "r.rx is used before r.once.Do, which sets it, and held across it: read it after the Do"
	r.once.Do(r.build)
	return rx != nil
}

type Table struct {
	once sync.Once
	rows []string
}

func (t *Table) Rows() []string {
	t.once.Do(func() {
		t.rows = append(t.rows, "a")
		t.once.Do(func() {}) // ERROR translate "t.once.Do called from the function passed to t.once.Do: Do waits for its own function to return (Go deadlocks)"
	})
	return t.rows
}

type Index struct {
	once sync.Once
	keys []string
}

func (x *Index) Keys() []string {
	x.once.Do(x.load)
	return x.keys
}

func (x *Index) load() {
	x.keys = []string{"k"}
	fmt.Println(len(x.Keys())) // ERROR translate "x.Keys calls x.once.Do, from the function passed to x.once.Do: Do waits for its own function to return (Go deadlocks)"
}

type Spawn struct {
	once sync.Once
	n    int
}

func (s *Spawn) N() int {
	s.once.Do(func() {
		s.n = 1
		go func() {}() // ERROR translate "a goroutine started in the function passed to s.once.Do"
	})
	return s.n
}

func main() {
	r := New("a")
	r.Reset()
	fmt.Println(r.Pattern(), r.Early(), r.re() != nil)
	t := &Table{}
	x := &Index{}
	s := &Spawn{}
	fmt.Println(t.Rows(), x.Keys(), s.N())
}
