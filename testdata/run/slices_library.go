package main

// The slices functions written in GBC (stdlib/_src/slices,
// docs/design/0030-generic-stdlib.md): sorting, reversing and comparing
// elements with destructors exchanges them in place (the destructor
// counter only moves when the slices are dropped), and SortFunc orders
// ties as Go's pdqsort does. The Go twin is at the end of the file.

import (
	"fmt"
	"slices"
	"strconv"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct {
	name string
	key  int
}

func (r mut[Res]) Drop() { drops.Add(1) }

func byKey(a, b ref[Res]) int { return a.key - b.key }

func names(rs view[Res]) string {
	out := ""
	for i := range rs {
		out += rs[i].name + " "
	}
	return out
}

func main() {
	{
		rs := []Res{}
		for i := 0; i < 40; i++ {
			rs = append(rs, Res{name: "r" + strconv.Itoa(i), key: (i * 7) % 5})
		}
		slices.SortFunc(mut(rs), byKey)
		fmt.Println(names(rs[:]))
		fmt.Println(slices.IsSortedFunc(&rs, byKey), "drops:", drops.Load())
		slices.Reverse(mut(rs[10:]))
		fmt.Println(names(rs[:12]), slices.IsSortedFunc(&rs, byKey), "drops:", drops.Load())
	}
	fmt.Println("after scope, drops:", drops.Load())
	words := []string{"pear", "fig", "apple", "fig", "kiwi"}
	other := clone(words)
	slices.Sort(mut(words))
	fmt.Println(words, slices.IsSorted(&words), slices.Equal(&words, &other))
	slices.Sort(mut(other))
	fmt.Println(slices.Equal(&words, &other), slices.Equal(&words, words[:4]))
	fs := []float64{2, -1, 0.5, 2}
	slices.Sort(mut(fs))
	fmt.Println(fs, slices.IsSorted(&fs))
}

// Go twin (same output; Go has no destructors, so the twin adds the 40
// drops at the end of the scope by hand):
//
//	package main
//
//	import (
//		"fmt"
//		"slices"
//		"strconv"
//	)
//
//	type Res struct {
//		name string
//		key  int
//	}
//
//	var drops int
//
//	func byKey(a, b Res) int { return a.key - b.key }
//
//	func names(rs []Res) string {
//		out := ""
//		for i := range rs {
//			out += rs[i].name + " "
//		}
//		return out
//	}
//
//	func main() {
//		{
//			rs := []Res{}
//			for i := 0; i < 40; i++ {
//				rs = append(rs, Res{name: "r" + strconv.Itoa(i), key: (i * 7) % 5})
//			}
//			slices.SortFunc(rs, byKey)
//			fmt.Println(names(rs))
//			fmt.Println(slices.IsSortedFunc(rs, byKey), "drops:", drops)
//			slices.Reverse(rs[10:])
//			fmt.Println(names(rs[:12]), slices.IsSortedFunc(rs, byKey), "drops:", drops)
//		}
//		drops += 40
//		fmt.Println("after scope, drops:", drops)
//		words := []string{"pear", "fig", "apple", "fig", "kiwi"}
//		other := slices.Clone(words)
//		slices.Sort(words)
//		fmt.Println(words, slices.IsSorted(words), slices.Equal(words, other))
//		slices.Sort(other)
//		fmt.Println(slices.Equal(words, other), slices.Equal(words, words[:4]))
//		fs := []float64{2, -1, 0.5, 2}
//		slices.Sort(fs)
//		fmt.Println(fs, slices.IsSorted(fs))
//	}
