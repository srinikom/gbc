// gocompat

package main

// "In place or new" reflect.Values (docs/design/0075-reflect-build-then-store.md
// decision 3 (B); M92 T4): a Value variable declared from the target it
// is finally stored into and otherwise assigned a constructor gets an
// anchor and a flag; the final self-store is emitted only when the
// variable holds a new value. Shapes from mapstructure: decodeSlice (a
// nil target and an existing one, grown with reflect.Append, a
// ZeroFields flag forcing a new slice over an existing one), decodePtr
// (a nil pointer allocated, an early error return before the store
// leaving the target nil, as Go), decodeArray (a zero array replaced by
// a new one, a non-zero one filled in place). A Res with a destructor
// rides in the values; the leak check and sanitizers cover the anchor
// dropped on an early return and the old target value destroyed when
// replaced (go run never calls Drop, so the counter is not printed; a
// variant printing it after each step showed 8 drops when ZeroFields
// replaced the slice, 1 for the filled anchor given up by decodePtr, 2
// for the replaced pointer, 1 for the array anchor given up).

import (
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

type Item struct {
	N   int
	Res []Res
}

type Config struct{ ZeroFields bool }

type Decoder struct{ config Config }

// decodeItem fills an Item from an int; a negative one is an error, one
// of 100 or more an error after the Item is filled.
func (d *Decoder) decodeItem(data int, val reflect.Value) error {
	if data < 0 {
		return errors.New("negative")
	}
	val.Field(0).SetInt(int64(data))
	res := val.Field(1)
	res.Set(reflect.Append(res, reflect.ValueOf(Res{name: fmt.Sprint("r", data)})))
	if data >= 100 {
		return errors.New("too big") // after filling
	}
	return nil
}

func (d *Decoder) decodeSlice(data []int, val reflect.Value) error {
	sliceType := val.Type()
	valElemType := sliceType.Elem()
	valSlice := val
	if valSlice.IsNil() || d.config.ZeroFields {
		valSlice = reflect.MakeSlice(sliceType, len(data), len(data))
	}
	var errs []string
	for i := 0; i < len(data); i++ {
		for valSlice.Len() <= i {
			valSlice = reflect.Append(valSlice, reflect.Zero(valElemType))
		}
		currentField := valSlice.Index(i)
		if err := d.decodeItem(data[i], currentField); err != nil {
			errs = append(errs, err.Error())
		}
	}
	val.Set(valSlice)
	if len(errs) > 0 {
		return fmt.Errorf("%d errors", len(errs))
	}
	return nil
}

func (d *Decoder) decodePtr(data int, val reflect.Value) (bool, error) {
	valElemType := val.Type().Elem()
	if val.CanSet() {
		realVal := val
		if realVal.IsNil() || d.config.ZeroFields {
			realVal = reflect.New(valElemType)
		}
		if err := d.decodeItem(data, reflect.Indirect(realVal)); err != nil {
			return false, err
		}
		val.Set(realVal)
	}
	return false, nil
}

func (d *Decoder) decodeArray(data []int, val reflect.Value) error {
	valArray := val
	if valArray.Index(0).Field(0).Int() == 0 || d.config.ZeroFields {
		valArray = reflect.New(val.Type()).Elem()
	}
	for i := 0; i < len(data); i++ {
		currentField := valArray.Index(i)
		if err := d.decodeItem(data[i], currentField); err != nil {
			return err
		}
	}
	val.Set(valArray)
	return nil
}

type Target struct {
	S   []Item
	P   *Item
	Arr [2]Item
}

func show(t *Target) {
	fmt.Print("S:")
	for _, it := range t.S {
		fmt.Print(" ", it.N, "/", len(it.Res))
	}
	if t.P == nil {
		fmt.Print(" P: nil")
	} else {
		fmt.Print(" P: ", t.P.N, "/", len(t.P.Res))
	}
	fmt.Print(" Arr:")
	for _, it := range t.Arr {
		fmt.Print(" ", it.N, "/", len(it.Res))
	}
	fmt.Println()
}

// field is the settable Value of t's field i (a helper returning
// reflect.MutValue[a], 0075 decision 2).
func field(t *Target, i int) reflect.Value {
	return reflect.ValueOf(t).Elem().Field(i)
}

func main() {
	d := &Decoder{}
	var t Target

	// nil target: a new slice built and stored
	fmt.Println(d.decodeSlice([]int{1, 2}, field(&t, 0)))
	show(&t)
	// existing target: filled in place, grown with reflect.Append
	fmt.Println(d.decodeSlice([]int{5, 6, 7}, field(&t, 0)))
	show(&t)
	// a decode error on an element: the slice is still stored
	fmt.Println(d.decodeSlice([]int{8, -1, 9, 4}, field(&t, 0)))
	show(&t)
	// ZeroFields: a new slice replaces the existing one
	d.config.ZeroFields = true
	fmt.Println(d.decodeSlice([]int{3}, field(&t, 0)))
	show(&t)
	d.config.ZeroFields = false

	// early error returns before the store: the pointer stays nil
	fmt.Println(d.decodePtr(-1, field(&t, 1)))
	show(&t)
	fmt.Println(d.decodePtr(100, field(&t, 1)))
	show(&t)
	// nil pointer: a new Item allocated and stored
	fmt.Println(d.decodePtr(4, field(&t, 1)))
	show(&t)
	// existing pointer: filled in place
	fmt.Println(d.decodePtr(6, field(&t, 1)))
	show(&t)
	// ZeroFields: a new Item replaces the existing one
	d.config.ZeroFields = true
	fmt.Println(d.decodePtr(9, field(&t, 1)))
	show(&t)
	d.config.ZeroFields = false

	// a zero array: a new one built and stored
	fmt.Println(d.decodeArray([]int{1, 2}, field(&t, 2)))
	show(&t)
	// a non-zero array: filled in place
	fmt.Println(d.decodeArray([]int{3}, field(&t, 2)))
	show(&t)
	// a zero array and an error: nothing stored
	t.Arr = [2]Item{}
	fmt.Println(d.decodeArray([]int{7, -2}, field(&t, 2)))
	show(&t)
}
