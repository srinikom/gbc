package driver_test

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// TestStdDifferentialMapsGo: package maps in Go programs
// (docs/design/0071-maps-rest.md): Keys, Values, All, Collect, Equal,
// Clone, Copy, Insert, DeleteFunc and EqualFunc over seeded random maps
// of int, string, []int and struct values, some of them nil, with Go's
// callbacks (the translator lends non-copyable values to them, 0058).
// No value is written through after a Clone, Copy or Insert, so the
// class 2 divergence of 0071 decisions 1-3 does not show.
func TestStdDifferentialMapsGo(t *testing.T) {
	r := rand.New(rand.NewSource(13))
	keys := []string{"a", "b", "c", "d", "e", "f", "g"}
	maybeNil := func() bool { return r.Intn(6) == 0 }
	// pick returns up to n distinct keys (a map literal's keys are unique)
	pick := func(n int) []string {
		var out []string
		for _, i := range r.Perm(len(keys))[:n] {
			out = append(out, keys[i])
		}
		return out
	}
	ints := func() string {
		if maybeNil() {
			return "map[string]int(nil)"
		}
		var b strings.Builder
		b.WriteString("map[string]int{")
		for _, k := range pick(r.Intn(6)) {
			fmt.Fprintf(&b, "%q: %d, ", k, r.Intn(5))
		}
		return b.String() + "}"
	}
	var calls strings.Builder
	for i := 0; i < 40; i++ {
		a, b := ints(), ints()
		if i%3 == 0 {
			b = a
		}
		var w, s, u, rs strings.Builder
		w.WriteString("map[string]string{")
		for _, k := range pick(r.Intn(5)) {
			fmt.Fprintf(&w, "%q: %q, ", k, keys[r.Intn(len(keys))]+"x")
		}
		for _, m := range []*strings.Builder{&s, &u} {
			m.WriteString("map[string][]int{")
			for _, k := range pick(r.Intn(5)) {
				fmt.Fprintf(m, "%q: {", k)
				for j := r.Intn(4); j > 0; j-- {
					fmt.Fprintf(m, "%d, ", r.Intn(4))
				}
				m.WriteString("}, ")
			}
		}
		rs.WriteString("map[string]Rec{")
		for _, k := range pick(r.Intn(5)) {
			fmt.Fprintf(&rs, "%q: {%q, %d}, ", k, keys[r.Intn(len(keys))], r.Intn(3))
		}
		ws, ss, us, rss := w.String()+"}", s.String()+"}", u.String()+"}", rs.String()+"}"
		switch {
		case i%5 == 2:
			ws, ss = "map[string]string(nil)", "map[string][]int(nil)"
		case i%5 == 3:
			us, rss = "map[string][]int(nil)", "map[string]Rec(nil)"
		case i%4 == 1:
			us = ss
		}
		// variables, not literal arguments: the translator passes
		// borrows of them (a nil literal is not a place to borrow)
		fmt.Fprintf(&calls, "\t{\n\t\ta, b, w, s, u, rs := %s, %s, %s, %s, %s, %s\n\t\trun(a, b, w, s, u, rs)\n\t}\n", a, b, ws, ss, us, rss)
	}
	src := `package main

import (
	"fmt"
	"maps"
	"slices"
)

type Rec struct {
	Name string
	N    int
}

func run(a, b map[string]int, w map[string]string, s, u map[string][]int, rs map[string]Rec) {
	fmt.Println(slices.Sorted(maps.Keys(a)), slices.Sorted(maps.Values(a)), slices.Sorted(maps.Values(w)))
	sum, n := 0, 0
	for k, v := range maps.All(a) {
		sum += len(k) * v
	}
	for _, xs := range maps.All(s) {
		n += len(xs)
	}
	fmt.Println(sum, n)
	c := maps.Collect(maps.All(a))
	fmt.Println(c, maps.Equal(a, c), maps.Equal(a, b), maps.Equal(w, w))

	ac := maps.Clone(a)
	if ac == nil {
		ac = map[string]int{}
	}
	ac["z"] = 9
	wc, sc, rc := maps.Clone(w), maps.Clone(s), maps.Clone(rs)
	fmt.Println(a, ac, a == nil, maps.Clone(a) == nil, wc, sc, rc, maps.Clone(s) == nil)

	d := map[string]int{"q": 1}
	maps.Copy(d, b)
	maps.Copy(d, a)
	ds := map[string][]int{"q": {7}}
	maps.Copy(ds, u)
	maps.Copy(ds, s)
	dr := map[string]Rec{}
	maps.Copy(dr, rs)
	fmt.Println(d, ds, dr)

	e := map[string]int{"q": 2}
	maps.Insert(e, maps.All(b))
	es := map[string][]int{}
	maps.Insert(es, maps.All(s))
	ew := map[string]string{}
	maps.Insert(ew, maps.All(w))
	fmt.Println(e, es, ew)

	maps.DeleteFunc(ac, func(k string, v int) bool { return v%2 == 0 })
	maps.DeleteFunc(wc, func(k string, v string) bool { return k < "c" || v > "dx" })
	maps.DeleteFunc(sc, func(k string, v []int) bool { return len(v) > 1 })
	maps.DeleteFunc(rc, func(k string, v Rec) bool { return v.N > 0 })
	maps.DeleteFunc(a, func(k string, v int) bool { return true })
	fmt.Println(ac, wc, sc, rc, a, len(a))

	fmt.Println(maps.EqualFunc(b, c, func(x, y int) bool { return x == y }),
		maps.EqualFunc(b, c, func(x, y int) bool { return x%2 == y%2 }),
		maps.EqualFunc(s, u, func(x, y []int) bool { return slices.Equal(x, y) }),
		maps.EqualFunc(b, rs, func(x int, y Rec) bool { return x == y.N }),
		maps.EqualFunc(w, wc, func(x, y string) bool { return x == y }))
}

func main() {
` + calls.String() + `}
`
	goDiffRun(t, src)
}
