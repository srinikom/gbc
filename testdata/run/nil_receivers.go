// gocompat
// Methods called on nil pointers (docs/design/0058-nilable-receivers.md):
// a method whose body tests its receiver against nil gets a nil-able
// receiver, so Go code that calls it on a nil pointer keeps its
// behaviour: the shapes of fatih/color (Equals), Masterminds/semver
// (Equal, v == o), google/shlex (Token.Equal), mapstructure
// (Error.WrappedErrors), a tree walked through nil fields, method
// values of a nil pointer, a list walked by reassigning the receiver and
// nil-compared parameters taking &x and nil.
package main

import (
	"errors"
	"fmt"
	"strings"
)

type Attribute int

// fatih/color
type Color struct {
	params []Attribute
}

func New(a ...Attribute) *Color { return &Color{params: a} }

func (c *Color) Equals(c2 *Color) bool {
	if c == nil && c2 == nil {
		return true
	}
	if c == nil || c2 == nil {
		return false
	}
	if len(c.params) != len(c2.params) {
		return false
	}
	counts := make(map[Attribute]int, len(c.params))
	for _, attr := range c.params {
		counts[attr]++
	}
	for _, attr := range c2.params {
		if counts[attr] == 0 {
			return false
		}
		counts[attr]--
	}
	return true
}

// Masterminds/semver
type Version struct {
	major, minor, patch uint64
	pre                 string
}

func (v *Version) Compare(o *Version) int {
	if d := cmp(v.major, o.major); d != 0 {
		return d
	}
	if d := cmp(v.minor, o.minor); d != 0 {
		return d
	}
	return cmp(v.patch, o.patch)
}

func cmp(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func (v *Version) Equal(o *Version) bool {
	if v == o {
		return true
	}
	if v == nil || o == nil {
		return false
	}
	return v.Compare(o) == 0
}

// google/shlex
type TokenType int

type Token struct {
	tokenType TokenType
	value     string
}

func (a *Token) Equal(b *Token) bool {
	if a == nil || b == nil {
		return false
	}
	if a.tokenType != b.tokenType {
		return false
	}
	return a.value == b.value
}

// mapstructure
type Error struct {
	Errors []string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%d error(s) decoding:\n\n%s", len(e.Errors), strings.Join(e.Errors, "\n"))
}

func (e *Error) WrappedErrors() []error {
	if e == nil {
		return nil
	}
	result := make([]error, len(e.Errors))
	for i, e := range e.Errors {
		result[i] = errors.New(e)
	}
	return result
}

// a tree walked through nil fields
type Tree struct {
	val         int
	left, right *Tree
}

func (t *Tree) Len() int {
	if t == nil {
		return 0
	}
	return 1 + t.left.Len() + t.right.Len()
}

func (t *Tree) Insert(v int) {
	if t == nil {
		return
	}
	if v < t.val {
		if t.left == nil {
			t.left = &Tree{val: v}
			return
		}
		t.left.Insert(v)
		return
	}
	if t.right == nil {
		t.right = &Tree{val: v}
		return
	}
	t.right.Insert(v)
}

func (t *Tree) Walk(visit func(int)) {
	if t == nil {
		return
	}
	t.left.Walk(visit)
	visit(t.val)
	t.right.Walk(visit)
}

// a list walked by reassigning the receiver
type List struct {
	v    int
	next *List
}

func (l *List) Sum() int {
	s := 0
	for l != nil {
		s += l.v
		l = l.next
	}
	return s
}

// a config with defaults for a nil receiver
type Config struct {
	name  string
	limit int
}

func (c *Config) Name() string {
	if c == nil || c.name == "" {
		return "default"
	}
	return c.name
}

func (c *Config) Limit() int {
	if c != nil && c.limit > 0 {
		return c.limit
	}
	return 10
}

// a nil-compared parameter (M37) taking &x and nil
func describe(c *Config) string {
	if c == nil {
		return "<nil config>"
	}
	return c.name
}

func main() {
	var none *Color
	red := New(1, 31)
	red2 := New(31, 1)
	blue := New(34)
	fmt.Println(none.Equals(nil), none.Equals(red), red.Equals(none), red.Equals(red2), red.Equals(blue))

	var nv *Version
	v1 := &Version{1, 2, 3, ""}
	v2 := &Version{1, 2, 3, "rc1"}
	v3 := &Version{1, 3, 0, ""}
	fmt.Println(nv.Equal(nil), nv.Equal(v1), v1.Equal(v1), v1.Equal(v2), v1.Equal(v3))

	var nt *Token
	t1 := &Token{1, "echo"}
	t2 := &Token{1, "echo"}
	t3 := Token{2, "echo"}
	fmt.Println(nt.Equal(nil), nt.Equal(t1), t1.Equal(t2), t1.Equal(&t3), t3.Equal(t1))

	var ne *Error
	e := &Error{Errors: []string{"a: bad", "b: worse"}}
	fmt.Println(len(ne.WrappedErrors()), ne.WrappedErrors() == nil, len(e.WrappedErrors()), e.WrappedErrors()[1])

	var tree *Tree
	fmt.Println(tree.Len())
	tree.Insert(1)
	tree = &Tree{val: 5}
	for _, v := range []int{3, 8, 1, 4, 9} {
		tree.Insert(v)
	}
	var vals []int
	tree.Walk(func(v int) { vals = append(vals, v) })
	fmt.Println(tree.Len(), vals)

	var nc *Config
	c := Config{name: "x", limit: 3}
	fmt.Println(nc.Name(), nc.Limit(), c.Name(), c.Limit(), (&Config{}).Name())
	fmt.Println(describe(nil), describe(&c), describe(nc))

	var nl *List
	l := &List{1, &List{2, &List{3, nil}}}
	fmt.Println(nl.Sum(), l.Sum(), l.next.Sum())

	f := nc.Name
	g := c.Name
	h := tree.Len
	fmt.Println(f(), g(), h())
}
