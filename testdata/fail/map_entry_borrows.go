package main

// Map-entry borrows in Go (M59, docs/design/0045-generic-and-map-borrows.md
// decision 7): while an entry returned by a //gbc:result function is
// used, the whole map is frozen: no insert, entry assignment, delete,
// clear, move or reassignment, and a mutable entry result excludes reads.

import "fmt"

type Counter struct{ N int }

type Registry struct {
	byName map[string]*Counter
}

//gbc:result borrows(r)
func (r *Registry) Get(name string) *Counter { return r.byName[name] }

func (r *Registry) Add(name string) { r.byName[name] = &Counter{} }

//gbc:result borrows(m)
func lookup(m map[string]*Counter, k string) *Counter { return m[k] }

//gbc:result borrows(m)
func peek(m map[string]*Counter, k string) *Counter { return m[k] }

//gbc:result borrows(m)
func tags(m map[string][]int, k string) []int { return m[k] }

//gbc:param m=own
func consume(m map[string]*Counter) int { return len(m) }

func insertWhileUsed() {
	m := map[string]*Counter{"a": {1}}
	c := lookup(m, "a")
	c.N++
	m["b"] = &Counter{2} // ERROR borrow "cannot insert into map m because it is borrowed"
	fmt.Println(c.N)
}

func overwriteWhileUsed() {
	m := map[string]*Counter{"a": {1}}
	c := peek(m, "a")
	m["a"] = &Counter{2} // ERROR borrow "cannot insert into map m because it is borrowed"
	fmt.Println(c.N)
}

func deleteWhileUsed() {
	m := map[string]*Counter{"a": {1}}
	c := peek(m, "a")
	delete(m, "a") // ERROR borrow "cannot delete from map m because it is borrowed"
	fmt.Println(c.N)
}

func clearWhileUsed() {
	m := map[string]*Counter{"a": {1}}
	c := peek(m, "a")
	clear(m) // ERROR borrow "cannot borrow m as mutable because it is also borrowed as shared"
	fmt.Println(c.N)
}

func moveWhileUsed() {
	m := map[string]*Counter{"a": {1}}
	c := peek(m, "a")
	fmt.Println(consume(m)) // ERROR borrow "cannot move out of m because it is borrowed"
	fmt.Println(c.N)
}

func reassignWhileUsed() {
	m := map[string]*Counter{"a": {1}}
	c := peek(m, "a")
	m = map[string]*Counter{} // ERROR borrow "cannot assign to m because it is borrowed"
	fmt.Println(c.N, len(m))
}

func appendWhileUsed() {
	m := map[string][]int{"a": {1}}
	ts := tags(m, "a")
	m["b"] = append(m["b"], 2) // ERROR borrow "cannot insert into map m because it is borrowed"
	fmt.Println(ts)
}

func entryWrittenWhileUsed() {
	m := map[string]*Counter{"a": {1}}
	c := peek(m, "a")
	m["a"].N++ // ERROR borrow "cannot borrow m as mutable because it is also borrowed as shared"
	fmt.Println(c.N)
}

func readWhileMutablyUsed() {
	m := map[string]*Counter{"a": {1}, "b": {2}}
	c := lookup(m, "a")
	fmt.Println(len(m)) // ERROR borrow "cannot use m because it is mutably borrowed"
	c.N++
}

func twoMutableEntries() {
	m := map[string]*Counter{"a": {1}, "b": {2}}
	c := lookup(m, "a")
	d := lookup(m, "b") // ERROR borrow "cannot borrow m as mutable more than once at a time"
	c.N++
	d.N++
}

func methodWhileUsed() {
	r := Registry{byName: map[string]*Counter{"a": {1}}}
	c := r.Get("a")
	r.Add("b") // ERROR borrow "cannot borrow r as mutable because it is also borrowed as shared"
	fmt.Println(c.N)
}

func fieldWriteWhileUsed() {
	r := Registry{byName: map[string]*Counter{"a": {1}}}
	c := r.Get("a")
	r.byName["b"] = &Counter{2} // ERROR borrow "cannot insert into map r.byName because it is borrowed"
	fmt.Println(c.N)
}

func main() {
	insertWhileUsed()
	overwriteWhileUsed()
	deleteWhileUsed()
	clearWhileUsed()
	moveWhileUsed()
	reassignWhileUsed()
	appendWhileUsed()
	entryWrittenWhileUsed()
	readWhileMutablyUsed()
	twoMutableEntries()
	methodWhileUsed()
	fieldWriteWhileUsed()
}
