// sort.Sort(byAge(people)) with people a []P (maintenance, 2026-12-04;
// the conversion itself is left to M57): the conversion moves people, and
// the advice is to declare people as byAge, not a //gbc:clone, which
// would sort a copy.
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
	sort.Sort(byAge(people))
	fmt.Println(people) // CANNOT "people is used after it was moved (at line 25); byAge(people) converts people to byAge by moving it (Go's conversion shares the elements): declare people as byAge so its methods (and sort.Sort) borrow it"
}
