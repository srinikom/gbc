//go:build ignore

package main

// Go twin of bench/sorting.go.

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
)

type rec struct {
	key  int
	name string
}

func next(s *uint64) int {
	*s = *s*6364136223846793005 + 1442695040888963407
	return int(*s >> 33)
}

func ints(n int, seed uint64) []int {
	xs := make([]int, n)
	for i := 0; i < n; i++ {
		xs[i] = next(&seed) % 1000000
	}
	return xs
}

func strs(n int, seed uint64) []string {
	xs := make([]string, n)
	for i := 0; i < n; i++ {
		xs[i] = "k" + strconv.Itoa(next(&seed)%100000)
	}
	return xs
}

func recs(n int, seed uint64) []rec {
	xs := make([]rec, n)
	for i := 0; i < n; i++ {
		xs[i] = rec{key: next(&seed) % 1000, name: strconv.Itoa(i)}
	}
	return xs
}

func byKey(a, b rec) int { return a.key - b.key }

type recsByKey []rec

func (s recsByKey) Len() int           { return len(s) }
func (s recsByKey) Less(i, j int) bool { return s[i].key < s[j].key }
func (s recsByKey) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }

func floats(n int, seed uint64) []float64 {
	xs := make([]float64, n)
	for i := 0; i < n; i++ {
		xs[i] = float64(next(&seed)%1000000) / 7
	}
	return xs
}

func main() {
	phase := ""
	if len(os.Args) > 1 {
		phase = os.Args[1]
	}
	run := func(p string) bool { return phase == "" || phase == p }
	if run("sort") {
		total := 0
		for r := 0; r < 4; r++ {
			xs := ints(300000, uint64(r+1))
			slices.Sort(xs)
			total += xs[0] + xs[len(xs)/2] + xs[len(xs)-1]
		}
		fmt.Println("sort", total)
	}
	if run("sortstr") {
		xs := strs(200000, 7)
		slices.Sort(xs)
		fmt.Println("sortstr", xs[0], xs[len(xs)/2], xs[len(xs)-1])
	}
	if run("sortfunc") {
		xs := recs(300000, 11)
		slices.SortFunc(xs, byKey)
		fmt.Println("sortfunc", xs[0].key, xs[len(xs)/2].key, xs[len(xs)-1].key)
	}
	if run("stable") {
		xs := recs(200000, 13)
		slices.SortStableFunc(xs, byKey)
		fmt.Println("stable", xs[0].name, xs[len(xs)/2].name, xs[len(xs)-1].name)
	}
	if run("issorted") {
		xs := ints(1000000, 17)
		slices.Sort(xs)
		rs := recs(1000000, 19)
		slices.SortFunc(rs, byKey)
		ok := 0
		for r := 0; r < 40; r++ {
			if slices.IsSorted(xs) {
				ok++
			}
			if slices.IsSortedFunc(rs, byKey) {
				ok++
			}
		}
		fmt.Println("issorted", ok)
	}
	if run("scan") {
		rs := recs(1000000, 23)
		found := 0
		for r := 0; r < 40; r++ {
			k := 1000 + r
			found += slices.IndexFunc(rs, func(x rec) bool { return x.key == k })
			if slices.ContainsFunc(rs, func(x rec) bool { return x.key < 0 }) {
				found++
			}
		}
		fmt.Println("scan", found)
	}
	if run("equal") {
		xs := ints(1000000, 29)
		ys := slices.Clone(xs)
		ss := strs(200000, 31)
		ts := slices.Clone(ss)
		eq := 0
		for r := 0; r < 40; r++ {
			if slices.Equal(xs, ys) {
				eq++
			}
			if slices.Equal(ss, ts) {
				eq++
			}
		}
		fmt.Println("equal", eq)
	}
	if run("reverse") {
		xs := ints(1000000, 37)
		ss := strs(200000, 41)
		for r := 0; r < 41; r++ {
			slices.Reverse(xs)
			slices.Reverse(ss)
		}
		fmt.Println("reverse", xs[0], ss[0])
	}
	if run("sortints") {
		total := 0
		for r := 0; r < 3; r++ {
			xs := ints(300000, uint64(r+43))
			sort.Ints(xs)
			total += xs[len(xs)/2]
		}
		fs := floats(300000, 47)
		sort.Float64s(fs)
		ss := strs(200000, 53)
		sort.Strings(ss)
		fmt.Println("sortints", total, fs[len(fs)/2], ss[len(ss)/2])
	}
	if run("slice") {
		xs := recs(300000, 59)
		sort.Slice(xs, func(i, j int) bool { return xs[i].key < xs[j].key })
		fmt.Println("slice", xs[0].key, xs[len(xs)/2].key, xs[len(xs)-1].key)
	}
	if run("slicestable") {
		xs := recs(200000, 61)
		sort.SliceStable(xs, func(i, j int) bool { return xs[i].key < xs[j].key })
		fmt.Println("slicestable", xs[0].name, xs[len(xs)/2].name, xs[len(xs)-1].name)
	}
	if run("search") {
		xs := ints(1000000, 67)
		sort.Ints(xs)
		ss := strs(200000, 71)
		sort.Strings(ss)
		fs := floats(200000, 73)
		sort.Float64s(fs)
		hits := 0
		for k := 0; k < 2000000; k++ {
			hits += sort.SearchInts(xs, k*7%1000000) % 3
			key := "k" + strconv.Itoa(k%100000)
			if k%5 == 0 {
				hits += sort.SearchStrings(ss, key) % 3
			}
			hits += sort.SearchFloat64s(fs, float64(k%100000)) % 3
		}
		fmt.Println("search", hits)
	}
	if run("aresorted") {
		xs := ints(1000000, 79)
		sort.Ints(xs)
		rs := recs(1000000, 83)
		sort.Slice(rs, func(i, j int) bool { return rs[i].key < rs[j].key })
		ok := 0
		for r := 0; r < 40; r++ {
			if sort.IntsAreSorted(xs) {
				ok++
			}
			if sort.SliceIsSorted(rs, func(i, j int) bool { return rs[i].key < rs[j].key }) {
				ok++
			}
		}
		fmt.Println("aresorted", ok)
	}
	if run("iface") {
		xs := recsByKey(recs(300000, 89))
		sort.Sort(xs)
		ys := recsByKey(recs(100000, 97))
		sort.Stable(ys)
		fmt.Println("iface", xs[len(xs)/2].key, ys[0].name, ys[len(ys)/2].name, sort.IsSorted(xs), sort.IsSorted(ys))
	}
}
