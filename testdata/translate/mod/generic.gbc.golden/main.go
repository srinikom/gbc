package main

import (
	"fmt"
	"strconv"

	"example.com/generic/coll"
)

func main() {
	fmt.Println(coll.Sum([]int{1, 2, 3}[:]), coll.Sum([]float64{0.5, 0.25}[:]))
	strs := coll.Map([]int{7, 8}[:], func(x int) string { return strconv.Itoa(x * 2) })
	fmt.Println(strs, len(strs))
	var s coll.Stack[int]
	s.Push(1)
	s.Push(2)
	fmt.Println(coll.Top(&s), s.Len())
	var names coll.Stack[string]
	names.Push("ada")
	fmt.Println(names.Len())
	c := coll.NewCounter[string]()
	_t1 := []string{"a", "b", "a"}
	for _i := range _t1 {
		w := &_t1[_i]
		c.Add(w)
	}
	fmt.Println(c.Get(&"a"), c.Get(&"b"), c.Get(&"z"))
}
