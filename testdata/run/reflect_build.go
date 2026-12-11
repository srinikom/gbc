// gocompat

package main

// Values built by reflect and stored into another Value
// (docs/design/0075-reflect-build-then-store.md; M92 T2): reflect.New,
// MakeMap, MakeSlice and Zero results that are navigated, set and then
// stored get an owned anchor (hoisted into a temporary) and are moved
// into their target with MutValue.Take. Shapes from the corpus: toml's
// unifyMap (map keys and values built per iteration), mapstructure's
// currentKey/currentVal (skipped on a decode error: the built values
// are dropped), nilValue (New(t).Elem() stored), addrVal (a MakeMap
// stored into a New box, filled through it, then stored into a map), a
// pointer field built and stored, a slice grown with
// x = reflect.Append(x, reflect.Zero(t)) then stored, go-querystring's
// reflect.New(t).Interface().(Encoder), toml's
// reflect.Zero(t).Interface() == v.Interface() and a func(data, rv
// reflect.Value) whose rv is set and a var declaration of a settable and
// a read-only Value (both split when emitted). A Res with a destructor rides in the
// built values; the counter is read while they all live (0 in both; go
// run never calls Drop), and the leak check and sanitizers cover their
// destruction: stored and replaced (decodeMap), skipped on a decode
// error, on an early return before the store and on a recovered panic.

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

type Inner struct {
	N   int
	Bag []Res
}

type Config struct {
	Ints  map[string]Inner
	Box   *Inner
	List  []Inner
	Name  string
	Maps  map[string]map[string]int
	Ptr   *Inner
	Count int
}

type Encoder interface {
	EncodeValues(key string) string
}

type Stamp struct{ N int }

func (s *Stamp) EncodeValues(key string) string { return fmt.Sprint(key, "=", s.N) }

type Pt struct{ X, Y int }

// decode sets v from data, a toy of mapstructure's decode.
func decode(data any, v reflect.Value) error {
	switch d := data.(type) {
	case int:
		v.SetInt(int64(d))
	case string:
		if d == "bad" {
			return errors.New("bad value")
		}
		if v.Kind() == reflect.String {
			v.SetString(d)
			return nil
		}
		v.Field(0).SetInt(int64(len(d)))
		f := v.Field(1)
		f.Set(reflect.Append(f, reflect.ValueOf(Res{name: d})))
	}
	return nil
}

// fill is toml's unify of one value.
func fill(rv reflect.Value, i int) {
	rv.Field(0).SetInt(int64(i))
	f := rv.Field(1)
	f.Set(reflect.Append(f, reflect.ValueOf(Res{name: fmt.Sprint("r", i)})))
}

// unifyMap is toml's: a key and a value built per entry, then stored.
func unifyMap(keys []string, rv reflect.Value) {
	if rv.IsNil() {
		rv.Set(reflect.MakeMap(rv.Type()))
	}
	for i, k := range keys {
		rvval := reflect.Indirect(reflect.New(rv.Type().Elem()))
		fill(rvval, i)
		rvkey := reflect.New(rv.Type().Key()).Elem()
		rvkey.SetString(k)
		rv.SetMapIndex(rvkey, rvval)
	}
}

// decodeMap is mapstructure's loop: an entry that fails to decode is
// skipped, its built key and value dropped.
func decodeMap(data map[string]string, val reflect.Value) []string {
	var errs []string
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	valMap := reflect.MakeMap(val.Type())
	for _, k := range keys {
		currentKey := reflect.Indirect(reflect.New(val.Type().Key()))
		if err := decode(k, currentKey); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		currentVal := reflect.Indirect(reflect.New(val.Type().Elem()))
		if err := decode(data[k], currentVal); err != nil {
			errs = append(errs, k+": "+err.Error())
			continue
		}
		valMap.SetMapIndex(currentKey, currentVal)
	}
	val.Set(valMap)
	return errs
}

// setNil is mapstructure's nilValue.
func setNil(val reflect.Value) {
	if !val.IsNil() && val.CanSet() {
		nilValue := reflect.New(val.Type()).Elem()
		val.Set(nilValue)
	}
}

// nested is mapstructure's addrVal: a map made, stored into a new box,
// filled through it, then stored into the outer map.
func nested(outer reflect.Value, key string, n int) {
	if outer.IsNil() {
		outer.Set(reflect.MakeMap(outer.Type()))
	}
	vMap := reflect.MakeMap(outer.Type().Elem())
	addrVal := reflect.New(vMap.Type())
	reflect.Indirect(addrVal).Set(vMap)
	for i := 0; i < n; i++ {
		reflect.Indirect(addrVal).SetMapIndex(reflect.ValueOf(fmt.Sprint("k", i)), reflect.ValueOf(i))
	}
	outer.SetMapIndex(reflect.ValueOf(key), reflect.Indirect(addrVal))
}

// buildBox builds a pointer field's value; it stops before the store on
// request, or panics there.
func buildBox(field reflect.Value, name string, stop string) bool {
	x := reflect.New(field.Type().Elem())
	if err := decode(name, x.Elem()); err != nil {
		return false
	}
	if stop == "return" {
		return false
	}
	if stop == "panic" {
		panic("before the store")
	}
	field.Set(x)
	return true
}

// grow builds a slice with x = reflect.Append(x, reflect.Zero(t)).
func grow(field reflect.Value, n int) {
	s := reflect.MakeSlice(field.Type(), 0, 0)
	for i := 0; i < n; i++ {
		s = reflect.Append(s, reflect.Zero(field.Type().Elem()))
		fill(s.Index(i), i+10)
	}
	field.Set(s)
}

// isEmpty is toml's check for a comparable struct.
func isEmpty(rv reflect.Value) bool {
	return reflect.Zero(rv.Type()).Interface() == rv.Interface()
}

// copyInt sets rv from data: settable and read-only declared together.
func copyInt(data, rv reflect.Value) {
	rv.SetInt(data.Int() * 2)
}

func show(c *Config) {
	keys := make([]string, 0, len(c.Ints))
	for k := range c.Ints {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Println(" Ints", k, c.Ints[k].N, len(c.Ints[k].Bag))
	}
	if c.Box != nil {
		fmt.Println(" Box", c.Box.N, c.Box.Bag[0].name)
	}
	for i, e := range c.List {
		fmt.Println(" List", i, e.N, e.Bag[0].name)
	}
	fmt.Println(" Maps", c.Maps, "Ptr nil:", c.Ptr == nil, "Count", c.Count)
}

func main() {
	c := Config{Ptr: &Inner{N: 1}}
	cv := reflect.ValueOf(&c).Elem()
	unifyMap([]string{"a", "b"}, cv.Field(0))
	fmt.Println("live:", drops.Load())
	errs := decodeMap(map[string]string{"x": "abc", "y": "bad", "z": "hello"}, cv.Field(0))
	fmt.Println("errors:", errs)
	fmt.Println("built:", buildBox(cv.Field(1), "box", ""))
	fmt.Println("early:", buildBox(cv.Field(5), "early", "return"))
	fmt.Println("bad:", buildBox(cv.Field(5), "bad", ""))
	func() {
		defer func() { fmt.Println("recovered:", recover()) }()
		buildBox(cv.Field(5), "panics", "panic")
	}()
	grow(cv.Field(2), 2)
	nested(cv.Field(4), "m", 2)
	copyInt(reflect.ValueOf(21), cv.Field(6))
	var dst, src reflect.Value = cv.Field(6), reflect.ValueOf(2)
	dst.SetInt(dst.Int() + src.Int())
	setNil(cv.Field(5))
	show(&c)

	m := reflect.New(reflect.TypeOf(Stamp{})).Interface().(Encoder)
	fmt.Println(m.EncodeValues("stamp"))
	p := Pt{}
	fmt.Println(isEmpty(reflect.ValueOf(p)))
	p.X = 1
	fmt.Println(isEmpty(reflect.ValueOf(p)))
}
