package main

// Conversions that only lend (M57, docs/design/0044-consuming-receivers.md
// decision 7): byAge(people) passed to sort.Sort becomes
// mut[byAge](mut(people)), byName(people).First() becomes
// ref[byName](&people).First(), and a receiver converted in its own
// method is converted as it is (mut[byAge](s)).

import (
	"fmt"
	"sort"
)

type P struct {
	Name string
	Age  int
}

type byAge []P

func (s byAge) Len() int           { return len(s) }
func (s byAge) Less(i, j int) bool { return s[i].Age < s[j].Age }
func (s byAge) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }

type byName []P

func (s byName) Len() int           { return len(s) }
func (s byName) Less(i, j int) bool { return s[i].Name < s[j].Name }
func (s byName) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }
func (s byName) First() string      { return s[0].Name }

func (s byName) SortByAge() { sort.Sort(byAge(s)) }

type Team struct{ Members []P }

func main() {
	people := []P{{"carol", 41}, {"alice", 30}, {"bob", 25}}
	sort.Sort(byAge(people))
	fmt.Println(people)
	fmt.Println(byName(people).First())
	sort.Sort(byName(people))
	byName(people).SortByAge()
	fmt.Println(people)
	t := Team{Members: []P{{"zed", 1}, {"amy", 2}}}
	sort.Sort(byName(t.Members))
	fmt.Println(t.Members, sort.IsSorted(byName(t.Members)))
}
