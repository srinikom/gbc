//go:build ignore

package main

// M29 sort and slices functions on large inputs (0030 decision 5: the
// library code must stay within 10% of the built-ins). An optional
// argument runs one phase: sort, sortstr, sortfunc, stable, issorted,
// scan, equal, reverse. Go twin: bench/go/sorting.go.

import (
	"fmt"
	"os"
	"slices"
	"strconv"
)

type rec struct {
	key  int
	name string
}

func next(s mut[uint64]) int {
	*s = *s*6364136223846793005 + 1442695040888963407
	return int(*s >> 33)
}

func ints(n int, seed uint64) []int {
	xs := make([]int, n)
	for i := 0; i < n; i++ {
		xs[i] = next(mut(seed)) % 1000000
	}
	return xs
}

func strs(n int, seed uint64) []string {
	xs := make([]string, n)
	for i := 0; i < n; i++ {
		xs[i] = "k" + strconv.Itoa(next(mut(seed))%100000)
	}
	return xs
}

func recs(n int, seed uint64) []rec {
	xs := make([]rec, n)
	for i := 0; i < n; i++ {
		xs[i] = rec{key: next(mut(seed)) % 1000, name: strconv.Itoa(i)}
	}
	return xs
}

func byKey(a, b ref[rec]) int { return a.key - b.key }

func main() {
	phase := ""
	if len(os.Args) > 1 {
		phase = clone(os.Args[1])
	}
	run := func(p ref[string]) bool { return phase == "" || phase == *p }
	if run(&"sort") {
		total := 0
		for r := 0; r < 4; r++ {
			xs := ints(300000, uint64(r+1))
			slices.Sort(mut(xs))
			total += xs[0] + xs[len(xs)/2] + xs[len(xs)-1]
		}
		fmt.Println("sort", total)
	}
	if run(&"sortstr") {
		xs := strs(200000, 7)
		slices.Sort(mut(xs))
		fmt.Println("sortstr", xs[0], xs[len(xs)/2], xs[len(xs)-1])
	}
	if run(&"sortfunc") {
		xs := recs(300000, 11)
		slices.SortFunc(mut(xs), byKey)
		fmt.Println("sortfunc", xs[0].key, xs[len(xs)/2].key, xs[len(xs)-1].key)
	}
	if run(&"stable") {
		xs := recs(200000, 13)
		slices.SortStableFunc(mut(xs), byKey)
		fmt.Println("stable", xs[0].name, xs[len(xs)/2].name, xs[len(xs)-1].name)
	}
	if run(&"issorted") {
		xs := ints(1000000, 17)
		slices.Sort(mut(xs))
		rs := recs(1000000, 19)
		slices.SortFunc(mut(rs), byKey)
		ok := 0
		for r := 0; r < 40; r++ {
			if slices.IsSorted(&xs) {
				ok++
			}
			if slices.IsSortedFunc(&rs, byKey) {
				ok++
			}
		}
		fmt.Println("issorted", ok)
	}
	if run(&"scan") {
		rs := recs(1000000, 23)
		found := 0
		for r := 0; r < 40; r++ {
			k := 1000 + r
			found += slices.IndexFunc(&rs, func(x ref[rec]) bool { return x.key == k })
			if slices.ContainsFunc(&rs, func(x ref[rec]) bool { return x.key < 0 }) {
				found++
			}
		}
		fmt.Println("scan", found)
	}
	if run(&"equal") {
		xs := ints(1000000, 29)
		ys := clone(xs)
		ss := strs(200000, 31)
		ts := clone(ss)
		eq := 0
		for r := 0; r < 40; r++ {
			if slices.Equal(&xs, &ys) {
				eq++
			}
			if slices.Equal(&ss, &ts) {
				eq++
			}
		}
		fmt.Println("equal", eq)
	}
	if run(&"reverse") {
		xs := ints(1000000, 37)
		ss := strs(200000, 41)
		for r := 0; r < 41; r++ {
			slices.Reverse(mut(xs))
			slices.Reverse(mut(ss))
		}
		fmt.Println("reverse", xs[0], ss[0])
	}
}
