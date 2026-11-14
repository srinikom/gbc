package main

import (
	"fmt"
	"sort"
	"strings"
)

type Stack struct {
	items []int
}

func (s *Stack) Push(v int) { s.items = append(s.items, v) }

func (s *Stack) Pop() int {
	v := s.items[len(s.items)-1]
	s.items = s.items[:len(s.items)-1]
	return v
}

func (s *Stack) Len() int { return len(s.items) }

type Person struct {
	Name string
	Age  int
}

func (p Person) String() string { return fmt.Sprintf("%s (%d)", p.Name, p.Age) }

func sum(xs []int) int {
	total := 0
	for _, x := range xs {
		total += x
	}
	return total
}

func scale(xs []float64, k float64) {
	for i := range xs {
		xs[i] *= k
	}
}

func greet(name string) string {
	return "hi " + name
}

func count(words []string) map[string]int {
	m := map[string]int{}
	for _, w := range words {
		m[strings.ToLower(w)]++
	}
	return m
}

func oldest(ps []Person) string {
	best := ps[0]
	for _, p := range ps {
		if p.Age > best.Age {
			best = p
		}
	}
	return best.Name
}

func main() {
	nums := []int{3, 1, 2}
	fmt.Println(sum(nums))
	fs := []float64{1, 2.5}
	scale(fs, 2)
	fmt.Println(fs)
	s := &Stack{}
	s.Push(1)
	s.Push(2)
	fmt.Println(s.Pop(), s.Len())
	user := "ann"
	fmt.Println(greet(user), greet("bob"), user)
	line := "a:b"
	i := strings.Index(line, ":")
	fmt.Println(line[:i], strings.ToUpper(line))
	c := count(strings.Fields("The cat the DOG"))
	keys := []string{}
	for k := range c {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Println(k, c[k])
	}
	ps := []Person{{"bo", 30}, {"al", 41}, {"cy", 25}}
	sort.Slice(ps, func(i, j int) bool { return ps[i].Age < ps[j].Age })
	for _, p := range ps {
		fmt.Println(p.String())
	}
	fmt.Println(oldest(ps))
	a := "x"
	b := a
	fmt.Println(a, b)
}
