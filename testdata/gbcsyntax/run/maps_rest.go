//go:build gbc

// The rest of package maps (docs/design/0071-maps-rest.md): Clone is the
// clone built-in, Copy clones the values it stores, Insert moves the
// yielded pairs in (insertRef clones borrowed ones), DeleteFunc and
// EqualFunc lend the values to their callback (by value when copyable).
// Res values count their destructions: each is destroyed exactly once,
// on delete, overwrite, the end of main or while a panic unwinds. Not Go
// syntax; the equivalent Go program is at the end.
package main

import (
	"fmt"
	"iter"
	"maps"
	"slices"
	"sync/atomic"
)

type Pt struct{ X, Y int }

type Rec struct {
	Name string
	Tags []string
}

type Res struct{ ID int }

var drops atomic.Int64

func (r mut[Res]) Drop() {
	drops.Add(1)
	fmt.Println("drop", r.ID)
}

// fresh yields owned Res values: Insert takes them.
func fresh(ids view[int]) iter.Seq2[string, Res] {
	return func(yield func(string, Res) bool) {
		for _, id := range ids {
			if !yield(fmt.Sprint("r", id), Res{ID: id}) {
				return
			}
		}
	}
}

func eqTags(a ref[Rec], b ref[Rec]) bool {
	return a.Name == b.Name && slices.Equal(a.Tags[:], b.Tags[:])
}

func main() {
	// Clone: basic, string, slice and struct values; nil stays nil.
	ints := map[string]int{"a": 1, "b": 2, "z": 0}
	ic := maps.Clone(&ints)
	ic["a"] = 10
	fmt.Println(ints, ic)
	strs := map[int]string{1: "one", 2: "two"}
	sc := maps.Clone(strs)
	sc[3] = "three"
	fmt.Println(strs, sc)
	sl := map[string][]int{"x": {1, 2}, "y": {3}}
	slc := maps.Clone(&sl)
	slc["x"][0] = 99
	fmt.Println(sl, slc)
	recs := map[string]Rec{"p": {Name: "p", Tags: []string{"a"}}}
	rc := maps.Clone(&recs)
	fmt.Println(maps.EqualFunc(&recs, &rc, eqTags))
	var nilm map[string]int
	nc := maps.Clone(&nilm)
	fmt.Println(nc == nil, len(nc))

	// Copy: values cloned into dst; overwritten keys replaced.
	dst := map[string][]int{"x": {0}, "w": {7}}
	maps.Copy(mut(dst), &sl)
	dst["y"] = append(dst["y"], 4)
	fmt.Println(dst, sl)
	pts := map[string]Pt{"o": {}}
	more := map[string]Pt{"u": {1, 2}}
	maps.Copy(mut(pts), &more)
	fmt.Println(pts)
	maps.Copy(mut(ints), &nilm)
	fmt.Println(ints)

	// Insert: owned values moved in, borrowed ones cloned (insertRef).
	res := map[string]Res{"r1": {ID: 100}}
	ids := []int{1, 2, 3}
	maps.Insert(mut(res), fresh(ids[:])) // r1's old value (100) is destroyed
	fmt.Println(len(res), drops.Load())
	byName := map[string]Rec{}
	maps.Insert(mut(byName), maps.All(&recs))
	fmt.Println(byName)
	sum := map[string]int{"q": 5}
	maps.Insert(mut(sum), maps.All(&ints))
	fmt.Println(sum)

	// DeleteFunc: copyable values passed by value; others lent.
	maps.DeleteFunc(mut(ints), func(k string, v int) bool { return v == 0 })
	fmt.Println(ints)
	maps.DeleteFunc(mut(sl), func(k string, v ref[[]int]) bool { return len(*v) > 1 })
	fmt.Println(sl)
	maps.DeleteFunc(mut(res), func(k string, r ref[Res]) bool { return r.ID%2 == 1 })
	fmt.Println(len(res), drops.Load())
	maps.DeleteFunc(mut(nilm), func(k string, v int) bool { return true })

	// A panicking callback: nothing is deleted, nothing leaks.
	func() {
		defer func() { fmt.Println("recovered:", recover(), len(res)) }()
		maps.DeleteFunc(mut(res), func(k string, r ref[Res]) bool {
			if r.ID == 2 {
				panic("boom")
			}
			return true
		})
	}()

	// EqualFunc: copyable values by value, of different types.
	a := map[string]int{"a": 1, "b": 2}
	b := map[string]float64{"a": 1, "b": 2}
	fmt.Println(maps.EqualFunc(&a, &b, func(x int, y float64) bool { return float64(x) == y }))
	b["b"] = 2.5
	fmt.Println(maps.EqualFunc(&a, &b, func(x int, y float64) bool { return float64(x) == y }))
	fmt.Println(maps.EqualFunc(&sl, &slc, func(x ref[[]int], y ref[[]int]) bool { return len(*x) == len(*y) }))
	empty := map[string]int{}
	fmt.Println(maps.EqualFunc(&nilm, &empty, func(x int, y int) bool { return false }))
	fmt.Println("end", drops.Load())
}

// Equivalent Go program (its output equals the golden):
//
//	package main
//
//	import (
//		"fmt"
//		"iter"
//		"maps"
//		"slices"
//	)
//
//	type Pt struct{ X, Y int }
//
//	type Rec struct {
//		Name string
//		Tags []string
//	}
//
//	type Res struct{ ID int }
//
//	var drops = 0
//
//	func drop(r Res) {
//		drops++
//		fmt.Println("drop", r.ID)
//	}
//
//	func fresh(ids []int) iter.Seq2[string, Res] {
//		return func(yield func(string, Res) bool) {
//			for _, id := range ids {
//				if !yield(fmt.Sprint("r", id), Res{ID: id}) {
//					return
//				}
//			}
//		}
//	}
//
//	func eqTags(a, b Rec) bool {
//		return a.Name == b.Name && slices.Equal(a.Tags, b.Tags)
//	}
//
//	func main() {
//		ints := map[string]int{"a": 1, "b": 2, "z": 0}
//		ic := maps.Clone(ints)
//		ic["a"] = 10
//		fmt.Println(ints, ic)
//		strs := map[int]string{1: "one", 2: "two"}
//		sc := maps.Clone(strs)
//		sc[3] = "three"
//		fmt.Println(strs, sc)
//		sl := map[string][]int{"x": {1, 2}, "y": {3}}
//		slc := maps.Clone(sl)
//		slc["x"] = []int{99, 2} // Go's Clone is shallow: GBC's copy owns its slices
//		fmt.Println(sl, slc)
//		recs := map[string]Rec{"p": {Name: "p", Tags: []string{"a"}}}
//		rc := maps.Clone(recs)
//		fmt.Println(maps.EqualFunc(recs, rc, eqTags))
//		var nilm map[string]int
//		nc := maps.Clone(nilm)
//		fmt.Println(nc == nil, len(nc))
//
//		dst := map[string][]int{"x": {0}, "w": {7}}
//		maps.Copy(dst, sl)
//		dst["y"] = append(dst["y"], 4)
//		fmt.Println(dst, sl)
//		pts := map[string]Pt{"o": {}}
//		maps.Copy(pts, map[string]Pt{"u": {1, 2}})
//		fmt.Println(pts)
//		maps.Copy(ints, nilm)
//		fmt.Println(ints)
//
//		res := map[string]Res{"r1": {ID: 100}}
//		for k, v := range fresh([]int{1, 2, 3}) {
//			if old, ok := res[k]; ok {
//				drop(old)
//			}
//			res[k] = v
//		}
//		fmt.Println(len(res), drops)
//		byName := map[string]Rec{}
//		maps.Insert(byName, maps.All(recs))
//		fmt.Println(byName)
//		sum := map[string]int{"q": 5}
//		maps.Insert(sum, maps.All(ints))
//		fmt.Println(sum)
//
//		maps.DeleteFunc(ints, func(k string, v int) bool { return v == 0 })
//		fmt.Println(ints)
//		maps.DeleteFunc(sl, func(k string, v []int) bool { return len(v) > 1 })
//		fmt.Println(sl)
//		for _, k := range slices.Sorted(maps.Keys(res)) {
//			if res[k].ID%2 == 1 {
//				drop(res[k])
//				delete(res, k)
//			}
//		}
//		fmt.Println(len(res), drops)
//		maps.DeleteFunc(nilm, func(k string, v int) bool { return true })
//
//		func() {
//			defer func() { fmt.Println("recovered:", recover(), len(res)) }()
//			maps.DeleteFunc(res, func(k string, r Res) bool {
//				if r.ID == 2 {
//					panic("boom")
//				}
//				return true
//			})
//		}()
//
//		a := map[string]int{"a": 1, "b": 2}
//		b := map[string]float64{"a": 1, "b": 2}
//		fmt.Println(maps.EqualFunc(a, b, func(x int, y float64) bool { return float64(x) == y }))
//		b["b"] = 2.5
//		fmt.Println(maps.EqualFunc(a, b, func(x int, y float64) bool { return float64(x) == y }))
//		fmt.Println(maps.EqualFunc(sl, slc, func(x, y []int) bool { return len(x) == len(y) }))
//		fmt.Println(maps.EqualFunc(nilm, map[string]int{}, func(x, y int) bool { return false }))
//		fmt.Println("end", drops)
//		drop(res["r2"])
//	}
