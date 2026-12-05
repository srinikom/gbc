// gocompat

// Value receivers on a named slice type (Go's sort.Interface idiom):
// methods that only read take the receiver by shared borrow, a Swap
// that writes elements by mutable borrow, and its writes are seen by
// the caller, as in Go, where the copied slice header shares the
// elements.
package main

import (
	"fmt"
	"sort"
	"strings"
)

type P struct {
	Name string
	Age  int
}

type byAge []P

func (s byAge) Len() int           { return len(s) }
func (s byAge) Less(i, j int) bool { return s[i].Age < s[j].Age }
func (s byAge) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }

func (s byAge) String() string {
	var b strings.Builder
	for i, p := range s {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s:%d", p.Name, p.Age)
	}
	return b.String()
}

// Rename writes an element field through the value receiver.
func (s byAge) Rename(i int, name string) { s[i].Name = name }

type words []string

func (w words) Len() int           { return len(w) }
func (w words) Less(i, j int) bool { return len(w[i]) < len(w[j]) }
func (w words) Swap(i, j int)      { w[i], w[j] = w[j], w[i] }

func main() {
	people := byAge{{"ann", 30}, {"bob", 10}, {"cid", 20}, {"dee", 25}}
	fmt.Println(people.Len(), people.Less(0, 1), people.Less(1, 0))
	people.Swap(0, 1)
	fmt.Println(people.String())
	people.Rename(0, "BOB")
	fmt.Println(people.String())
	sort.Sort(people)
	fmt.Println(people.String(), sort.IsSorted(people))

	ws := words{"ccc", "a", "dddd", "bb"}
	sort.Stable(ws)
	fmt.Println(ws, len(ws))

	var empty byAge
	sort.Sort(empty)
	fmt.Println(empty.Len(), sort.IsSorted(empty))
}
