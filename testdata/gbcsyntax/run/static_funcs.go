//go:build gbc

package main

// Static function values (docs/design/0081-image.md, "Amends 0013 and
// 0048"): a func(static, ...) value is a code pointer with no
// environment, made from a named function or a function literal that
// captures nothing (checked where it is made). It is Copy, Send and
// Sync: it may be stored in struct fields, slices, maps and a
// mutex-guarded package-level table, copied, called from several
// goroutines, lent as a func or func(sync, ...), and owned as a *func.
// Res values are destroyed on the normal path and when a call through a
// static value panics (leak check).

import (
	"fmt"
	"strings"
	"sync"
)

type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

type op func(static, a, b int) int

func add(a, b int) int { return a + b }

func mul(a, b int) int { return a * b }

func upper(s ref[string]) string { return strings.ToUpper(s) }

// entry is a registry entry: a name and two static functions.
type entry struct {
	name  string
	apply op
	show  func(static, s ref[string]) string
}

type table struct{ entries []entry }

var registry mutex[table]

// register stores f in the registry, as image.RegisterFormat does.
func register(name string, f func(static, a, b int) int) {
	g := registry.Lock()
	g.entries = append(g.entries, entry{name: name, apply: f, show: upper})
}

// lookup copies the static function registered under name.
func lookup(name ref[string]) (op, bool) {
	g := registry.Lock()
	for i := 0; i < len(g.entries); i++ {
		if g.entries[i].name == *name {
			return g.entries[i].apply, true
		}
	}
	return nil, false
}

// borrowed and owned take the value as the other closure forms.
func borrowed(f func(a, b int) int) int { return f(2, 3) }

func threadSafe(f func(sync, a, b int) int) int { return f(4, 5) }

func owned(f *func(a, b int) int) int { return f(6, 7) }

func boom(a, b int) int {
	r := Res{name: "in boom"}
	if b == 0 {
		panic("division by zero")
	}
	_ = r
	return a / b
}

func main() {
	register("add", add)
	register("mul", mul)
	register("sub", func(a, b int) int { return a - b }) // captures nothing
	register("div", boom)

	// copied out of the table, stored in a map and a slice, and called
	f, ok := lookup(&"mul")
	fmt.Println(ok, f(6, 7))
	g := f // Copy
	fmt.Println(f(2, 2), g(3, 3))
	m := map[string]op{"add": add}
	m["mul"] = g
	fmt.Println(m["add"](1, 2), m["mul"](4, 4))
	fs := []func(static, a, b int) int{add, mul, func(a, b int) int { return a % b }}
	for _, h := range fs {
		fmt.Println(h(17, 5))
	}

	// lent and owned as the other closure forms
	fmt.Println(borrowed(f), threadSafe(f), owned(f))
	var plain func(a, b int) int = g
	fmt.Println(plain(1, 1))

	// called from several goroutines through the shared table
	var wg sync.WaitGroup
	var mu mutex[[]string]
	names := []string{"add", "mul", "sub"}
	for i := range names {
		name := &names[i]
		wg.Go(func() {
			h, _ := lookup(name)
			out := fmt.Sprintf("%s %d", name, h(10, 3))
			l := mu.Lock()
			*l = append(*l, out)
		})
	}
	wg.Wait()
	{
		l := mu.Lock()
		for i := range names {
			for j := range *l {
				prefix := names[i] + " "
				if strings.HasPrefix(&(*l)[j], &prefix) {
					fmt.Println((*l)[j])
				}
			}
		}
	}

	// a nil static value, and a struct field read through a borrow
	var none op
	fmt.Println(none == nil, f != nil)
	{
		t := registry.Lock()
		e := &t.entries[0]
		fmt.Println(e.show(&e.name), e.apply(20, 22))
	}

	// a panic through a static value unwinds its frame
	d, _ := lookup(&"div")
	defer func() {
		fmt.Println("recovered:", recover())
	}()
	fmt.Println(d(8, 2))
	fmt.Println(d(1, 0))
}

/* The equivalent Go program (its go run output is static_funcs.out):
 *
 * package main
 *
 * import (
 * 	"fmt"
 * 	"strings"
 * 	"sync"
 * )
 *
 * type Res struct{ name string }
 *
 * type op func(a, b int) int
 *
 * func add(a, b int) int { return a + b }
 *
 * func mul(a, b int) int { return a * b }
 *
 * func upper(s *string) string { return strings.ToUpper(*s) }
 *
 * type entry struct {
 * 	name  string
 * 	apply op
 * 	show  func(s *string) string
 * }
 *
 * type table struct{ entries []entry }
 *
 * var registryMu sync.Mutex
 * var registry table
 *
 * func register(name string, f func(a, b int) int) {
 * 	registryMu.Lock()
 * 	defer registryMu.Unlock()
 * 	registry.entries = append(registry.entries, entry{name: name, apply: f, show: upper})
 * }
 *
 * func lookup(name *string) (op, bool) {
 * 	registryMu.Lock()
 * 	defer registryMu.Unlock()
 * 	for i := 0; i < len(registry.entries); i++ {
 * 		if registry.entries[i].name == *name {
 * 			return registry.entries[i].apply, true
 * 		}
 * 	}
 * 	return nil, false
 * }
 *
 * func borrowed(f func(a, b int) int) int { return f(2, 3) }
 *
 * func threadSafe(f func(a, b int) int) int { return f(4, 5) }
 *
 * func owned(f func(a, b int) int) int { return f(6, 7) }
 *
 * func boom(a, b int) int {
 * 	r := Res{name: "in boom"}
 * 	defer fmt.Println("drop", r.name)
 * 	if b == 0 {
 * 		panic("division by zero")
 * 	}
 * 	return a / b
 * }
 *
 * func str(s string) *string { return &s }
 *
 * func main() {
 * 	register("add", add)
 * 	register("mul", mul)
 * 	register("sub", func(a, b int) int { return a - b })
 * 	register("div", boom)
 *
 * 	f, ok := lookup(str("mul"))
 * 	fmt.Println(ok, f(6, 7))
 * 	g := f
 * 	fmt.Println(f(2, 2), g(3, 3))
 * 	m := map[string]op{"add": add}
 * 	m["mul"] = g
 * 	fmt.Println(m["add"](1, 2), m["mul"](4, 4))
 * 	fs := []func(a, b int) int{add, mul, func(a, b int) int { return a % b }}
 * 	for _, h := range fs {
 * 		fmt.Println(h(17, 5))
 * 	}
 *
 * 	fmt.Println(borrowed(f), threadSafe(f), owned(f))
 * 	var plain func(a, b int) int = g
 * 	fmt.Println(plain(1, 1))
 *
 * 	var wg sync.WaitGroup
 * 	var mu sync.Mutex
 * 	var l []string
 * 	names := []string{"add", "mul", "sub"}
 * 	for i := range names {
 * 		name := &names[i]
 * 		wg.Go(func() {
 * 			h, _ := lookup(name)
 * 			out := fmt.Sprintf("%s %d", *name, h(10, 3))
 * 			mu.Lock()
 * 			l = append(l, out)
 * 			mu.Unlock()
 * 		})
 * 	}
 * 	wg.Wait()
 * 	for i := range names {
 * 		for j := range l {
 * 			prefix := names[i] + " "
 * 			if strings.HasPrefix(l[j], prefix) {
 * 				fmt.Println(l[j])
 * 			}
 * 		}
 * 	}
 *
 * 	var none op
 * 	fmt.Println(none == nil, f != nil)
 * 	{
 * 		e := &registry.entries[0]
 * 		fmt.Println(e.show(&e.name), e.apply(20, 22))
 * 	}
 *
 * 	d, _ := lookup(str("div"))
 * 	defer func() {
 * 		fmt.Println("recovered:", recover())
 * 	}()
 * 	fmt.Println(d(8, 2))
 * 	fmt.Println(d(1, 0))
 * }
 */
