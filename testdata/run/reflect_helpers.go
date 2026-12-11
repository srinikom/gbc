// gocompat

package main

// Helpers returning a settable reflect.Value
// (docs/design/0075-reflect-build-then-store.md decision 2 (B); M92 T3):
// a translated function whose Value result comes from one parameter
// returns reflect.MutValue[a] tied to it. Shapes from the corpus: toml's
// indirect (recursive, allocating nil pointers on the way) and
// rvalue(v any), mapstructure's dereferencePtrToStructIfNeeded (a
// local navigation read, then returned), a helper's result navigated
// and set by the caller, a helper called on a Value the caller sets
// again afterwards, toml's unifyMap keys and values reached through
// indirect(reflect.New(t)) and stored with SetMapIndex (moved out with
// Take). A Res with a destructor rides in the built values; the leak
// check and sanitizers cover their destruction.

import (
	"fmt"
	"reflect"
	"sort"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

type Leaf struct {
	N   int
	Bag []Res
}

type Conf struct {
	Name  string
	Leaf  *Leaf
	Deep  **Leaf
	Table map[string]*Leaf
	Names map[string]string
	Plain Leaf
}

// rvalue returns a reflect.Value of v. All pointers are resolved.
func rvalue(v any) reflect.Value {
	return indirect(reflect.ValueOf(v))
}

// indirect follows pointers, allocating a new value for each nil one.
func indirect(v reflect.Value) reflect.Value {
	if v.Kind() != reflect.Ptr {
		return v
	}
	if v.IsNil() {
		v.Set(reflect.New(v.Type().Elem()))
	}
	return indirect(reflect.Indirect(v))
}

func isStructWithName(t reflect.Type, tag string) bool {
	_, ok := t.FieldByName(tag)
	return ok
}

// dereferencePtrToStructIfNeeded: a pointer to a struct with a field
// named tag is dereferenced, anything else returned as it is.
func dereferencePtrToStructIfNeeded(v reflect.Value, tag string) reflect.Value {
	if v.Kind() != reflect.Ptr || v.Elem().Kind() != reflect.Struct {
		return v
	}
	deref := v.Elem()
	derefT := deref.Type()
	if isStructWithName(derefT, tag) {
		return deref
	}
	return v
}

// fill sets a Leaf's fields through a settable Value.
func fill(v reflect.Value, n int64, name string) {
	v.Field(0).SetInt(n)
	bag := v.Field(1)
	bag.Set(reflect.Append(bag, reflect.ValueOf(Res{name: name})))
}

// unifyMap is toml's: per key, a value and a key are built, reached
// through indirect, filled and stored.
func unifyMap(rv reflect.Value, data map[string]int) {
	if rv.IsNil() {
		rv.Set(reflect.MakeMap(rv.Type()))
	}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		rvval := reflect.Indirect(reflect.New(rv.Type().Elem()))
		fill(indirect(rvval), int64(data[k]), "table."+k)
		rvkey := indirect(reflect.New(rv.Type().Key()))
		rvkey.SetString(k)
		rv.SetMapIndex(rvkey, rvval)
	}
}

// names fills a map[string]string: the built values are strings.
func names(rv reflect.Value, data []string) {
	rv.Set(reflect.MakeMap(rv.Type()))
	for i, k := range data {
		rvval := indirect(reflect.New(rv.Type().Elem()))
		rvval.SetString(fmt.Sprint("v", i))
		rvkey := indirect(reflect.New(rv.Type().Key()))
		rvkey.SetString(k)
		rv.SetMapIndex(rvkey, rvval)
	}
}

func decode(c *Conf) {
	rv := rvalue(c)
	rv.Field(0).SetString("conf")
	// the helper's result navigated and set by the caller
	fill(indirect(rv.Field(1)), 1, "leaf")
	// two pointers allocated on the way
	deep := indirect(rv.Field(2))
	deep.Field(0).SetInt(2)
	// rv set again after the helper's result is dead
	name := rv.Field(0).String()
	rv.Field(0).SetString(name + "!")
	unifyMap(rv.Field(3), map[string]int{"b": 2, "a": 1})
	names(rv.Field(4), []string{"x", "y"})
	// the struct field reached directly: indirect returns it
	plain := indirect(rv.Field(5))
	plain.Field(0).SetInt(5)
	// a pointer to a struct with a field N: dereferenced
	d := dereferencePtrToStructIfNeeded(rv.Field(1), "N")
	fmt.Println("deref kind:", d.Kind())
	dn := d.Field(0).Int()
	d.Field(0).SetInt(dn + 10)
	// a pointer to a struct without a field Missing: kept as a pointer
	p := dereferencePtrToStructIfNeeded(rv.Field(1), "Missing")
	fmt.Println("kept kind:", p.Kind())
	pn := p.Elem().Field(0).Int()
	p.Elem().Field(0).SetInt(pn + 100)
}

func main() {
	var c Conf
	decode(&c)
	fmt.Println(c.Name, c.Leaf.N, len(c.Leaf.Bag), (*c.Deep).N, c.Plain.N)
	keys := make([]string, 0, len(c.Table))
	for k := range c.Table {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Println(k, c.Table[k].N, c.Table[k].Bag[0].name)
	}
	fmt.Println(c.Names["x"], c.Names["y"], len(c.Names))
	// a non-pointer value in an any: rvalue reflects the interface's
	// pointer view; the Go program passes a pointer either way
	n := 3
	rvalue(&n).SetInt(4)
	fmt.Println(n)
	fmt.Println("drops while the values live:", drops.Load())
}
