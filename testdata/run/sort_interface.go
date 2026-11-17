package main

// sort.Sort, sort.Stable and sort.IsSorted on a user type implementing
// sort.Interface with a mutating Swap (docs/design/0030-generic-stdlib.md
// decision 4), over elements with destructors: sorting exchanges them in
// place, so the destructor counter only moves when the slice is dropped.
// sort.Slice and sort.SliceStable on the same elements. The Go twin is at
// the end of the file.

import (
	"fmt"
	"sort"
	"strconv"
	"sync/atomic"
)

var drops atomic.Int64

type Person struct {
	Name string
	Age  int
}

func (p mut[Person]) Drop() { drops.Add(1) }

type byAge []Person

func (s ref[byAge]) Len() int           { return len(*s) }
func (s ref[byAge]) Less(i, j int) bool { return (*s)[i].Age < (*s)[j].Age }
func (s mut[byAge]) Swap(i, j int)      { (*s)[i], (*s)[j] = (*s)[j], (*s)[i] }

func names(ps view[Person]) string {
	out := ""
	for i := range ps {
		out += ps[i].Name + ":" + strconv.Itoa(ps[i].Age) + " "
	}
	return out
}

func people(n int) []Person {
	ps := []Person{}
	for i := 0; i < n; i++ {
		ps = append(ps, Person{Name: "p" + strconv.Itoa(i), Age: 20 + (i*7)%6})
	}
	return ps
}

func main() {
	{
		ps := byAge(people(30))
		fmt.Println(sort.IsSorted(&ps))
		sort.Sort(mut(ps))
		fmt.Println(names(ps[:]))
		fmt.Println(sort.IsSorted(&ps), "drops:", drops.Load())
		qs := byAge(people(30))
		sort.Stable(mut(qs))
		fmt.Println(names(qs[:]))
		fmt.Println(sort.IsSorted(&qs), "drops:", drops.Load())
	}
	fmt.Println("after scope, drops:", drops.Load())
	{
		rs := people(25)
		sort.Slice(mut(rs), func(a, b ref[Person]) bool { return a.Age > b.Age })
		fmt.Println(names(rs[:]))
		sort.SliceStable(mut(rs), func(a, b ref[Person]) bool { return a.Name < b.Name })
		fmt.Println(names(rs[:5]), "drops:", drops.Load())
	}
	fmt.Println("after scope, drops:", drops.Load())
	var empty byAge
	sort.Sort(mut(empty))
	sort.Stable(mut(empty))
	fmt.Println(sort.IsSorted(&empty), len(empty))
}

// Go twin (same output; Go has no destructors, so the twin adds the drops
// at the end of each scope by hand):
//
//	package main
//
//	import (
//		"fmt"
//		"sort"
//		"strconv"
//	)
//
//	var drops int
//
//	type Person struct {
//		Name string
//		Age  int
//	}
//
//	type byAge []Person
//
//	func (s byAge) Len() int           { return len(s) }
//	func (s byAge) Less(i, j int) bool { return s[i].Age < s[j].Age }
//	func (s byAge) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }
//
//	func names(ps []Person) string {
//		out := ""
//		for i := range ps {
//			out += ps[i].Name + ":" + strconv.Itoa(ps[i].Age) + " "
//		}
//		return out
//	}
//
//	func people(n int) []Person {
//		ps := []Person{}
//		for i := 0; i < n; i++ {
//			ps = append(ps, Person{Name: "p" + strconv.Itoa(i), Age: 20 + (i*7)%6})
//		}
//		return ps
//	}
//
//	func main() {
//		{
//			ps := byAge(people(30))
//			fmt.Println(sort.IsSorted(ps))
//			sort.Sort(ps)
//			fmt.Println(names(ps[:]))
//			fmt.Println(sort.IsSorted(ps), "drops:", drops)
//			qs := byAge(people(30))
//			sort.Stable(qs)
//			fmt.Println(names(qs[:]))
//			fmt.Println(sort.IsSorted(qs), "drops:", drops)
//		}
//		drops += 60
//		fmt.Println("after scope, drops:", drops)
//		{
//			rs := people(25)
//			sort.Slice(rs, func(i, j int) bool { return rs[i].Age > rs[j].Age })
//			fmt.Println(names(rs[:]))
//			sort.SliceStable(rs, func(i, j int) bool { return rs[i].Name < rs[j].Name })
//			fmt.Println(names(rs[:5]), "drops:", drops)
//		}
//		drops += 25
//		fmt.Println("after scope, drops:", drops)
//		var empty byAge
//		sort.Sort(empty)
//		sort.Stable(empty)
//		fmt.Println(sort.IsSorted(empty), len(empty))
//	}
