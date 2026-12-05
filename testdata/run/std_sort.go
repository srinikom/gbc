// gocompat
// sort and slices built-ins (docs/design/0014-stdlib.md); see TestStdDifferentialSort.
package main

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
)

type Person struct {
	Name string
	Age  int
}

func main() {
	xs := []int{5, 2, 8, 1, 9, 3, 7, 4, 6, 0, 11, 15, 13, 12, 14, 10, 16, 19, 18, 17}
	sort.Ints(xs)
	fmt.Println(xs, sort.IntsAreSorted(xs), sort.SearchInts(xs, 7), sort.SearchInts(xs, 100))
	ss := []string{"pear", "apple", "fig", "banana"}
	slices.Sort(ss)
	i, found := slices.BinarySearch(ss, "fig")
	fmt.Println(ss, i, found, slices.Contains(ss, "kiwi"), slices.Index(ss, "pear"), slices.Max(ss), slices.Min(ss))
	fs := []float64{3, math.NaN(), -1, 0, math.Inf(-1), 2}
	sort.Float64s(fs)
	fmt.Println(fs, slices.Max(fs), slices.Min(fs))
	people := []Person{{"Alice", 30}, {"Bob", 25}, {"Carol", 30}, {"Dan", 20}}
	sort.Slice(people, func(a, b int) bool { return people[a].Age < people[b].Age })
	fmt.Println(people)
	slices.SortStableFunc(people, func(a, b Person) int { return strings.Compare(b.Name, a.Name) })
	fmt.Println(people, slices.IndexFunc(people, func(p Person) bool { return p.Age > 25 }))
	slices.Reverse(xs[:5])
	fmt.Println(xs[:6], slices.Equal(xs[:3], xs[:3]), slices.Equal(xs[:3], xs[1:4]))
	n := sort.Search(100, func(i int) bool { return i*i >= 50 })
	fmt.Println(n, slices.IsSortedFunc(people, func(a, b Person) int { return a.Age - b.Age }))
}
