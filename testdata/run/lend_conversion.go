// gocompat

// Conversions that only lend (docs/design/0044-consuming-receivers.md
// decision 7): sort.Sort(byAge(people)) with people a []P lends people
// as a byAge (mut[byAge](mut(people))) instead of moving it, so people
// is sorted in place and usable afterwards, as in Go. A Less that panics
// leaves people partly sorted and still usable after the recover.
package main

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

// SortByAge sorts by age through a conversion of its own receiver.
func (s byName) SortByAge() { sort.Sort(byAge(s)) }

// picky panics when it compares someone named "boom".
type picky []P

func (s picky) Len() int { return len(s) }
func (s picky) Less(i, j int) bool {
	if s[i].Name == "boom" || s[j].Name == "boom" {
		panic("cannot compare boom")
	}
	return s[i].Age < s[j].Age
}
func (s picky) Swap(i, j int) { s[i], s[j] = s[j], s[i] }

type Team struct{ Members []P }

// sortAll owns its parameter (the conversion of a parameter moves it).
func sortAll(ps []P) []P {
	sort.Sort(byAge(ps))
	return ps
}

// trySort sorts the team's members, recovering from a panicking Less.
func (t *Team) trySort() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered: %v", r)
		}
	}()
	sort.Sort(picky(t.Members))
	return nil
}

func main() {
	people := []P{{"carol", 41}, {"alice", 30}, {"bob", 25}}
	sort.Sort(byAge(people))
	fmt.Println(people)
	fmt.Println(byName(people).First(), byName(people).Len())
	sort.Sort(byName(people))
	fmt.Println(people, sort.IsSorted(byName(people)), sort.IsSorted(byAge(people)))
	byName(people).SortByAge()
	fmt.Println(people)

	t := Team{Members: []P{{"zed", 1}, {"amy", 2}}}
	sort.Sort(byName(t.Members))
	fmt.Println(t.Members)

	more := sortAll([]P{{"y", 9}, {"x", 8}})
	fmt.Println(more)

	odd := Team{Members: []P{{"dan", 50}, {"boom", 1}, {"eve", 20}}}
	fmt.Println(odd.trySort())
	fmt.Println(len(odd.Members), odd.Members[0].Name)
}
