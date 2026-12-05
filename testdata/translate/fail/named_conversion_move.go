// sort.Sort(byAge(people)) with people a []P lends people (M57,
// docs/design/0044-consuming-receivers.md decision 7;
// testdata/run/lend_conversion.go). A conversion that is stored still
// moves people, and the advice is to declare people as byAge, not a
// //gbc:clone, which would sort a copy.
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

func main() {
	people := []P{{"a", 3}, {"b", 1}}
	b := byAge(people)
	sort.Sort(b)
	fmt.Println(people) // CANNOT "people is used after it was moved (at line 26); byAge(people) converts people to byAge by moving it (Go's conversion shares the elements): declare people as byAge so its methods (and sort.Sort) borrow it"
}
