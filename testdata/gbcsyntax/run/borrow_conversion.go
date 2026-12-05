//go:build gbc

package main

// Borrow conversions (docs/design/0044-consuming-receivers.md decision
// 6): ref[T](r) and mut[T](r) lend a value as a type with the same
// underlying type, without moving it (Go's sort.Sort(byAge(people))).

import (
	"fmt"
	"sort"
)

type P struct {
	Name string
	Age  int
}

type byAge []P

func (s ref[byAge]) Len() int           { return len(s) }
func (s ref[byAge]) Less(i, j int) bool { return s[i].Age < s[j].Age }
func (s mut[byAge]) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }

type byName []P

func (s ref[byName]) Len() int           { return len(s) }
func (s ref[byName]) Less(i, j int) bool { return s[i].Name < s[j].Name }
func (s mut[byName]) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }

func (s ref[byName]) First() string { return clone(s[0].Name) }

type Celsius struct{ Deg float64 }
type Reading struct{ Deg float64 }

func (c mut[Celsius]) Warm(d float64) { c.Deg += d }

// sortBoth sorts a borrowed slice twice, through two named types.
func sortBoth(people mut[[]P]) {
	sort.Sort(mut[byName](people))
	fmt.Println(ref[byName](people).First()) // a shared reborrow of a mut
	fmt.Println(people)
	sort.Sort(mut[byAge](people))
}

type Team struct {
	Members []P
}

func main() {
	people := []P{{"carol", 41}, {"alice", 30}, {"bob", 25}}
	sort.Sort(mut[byAge](mut(people)))
	fmt.Println(people)
	fmt.Println(ref[byName](&people).First(), len(people))
	sortBoth(mut(people))
	fmt.Println(people)

	t := Team{Members: []P{{"zed", 1}, {"amy", 2}}}
	sort.Sort(mut[byName](mut(t.Members)))
	fmt.Println(t.Members)

	r := Reading{20}
	mut[Celsius](mut(r)).Warm(1.5)
	fmt.Println(r.Deg)
}
