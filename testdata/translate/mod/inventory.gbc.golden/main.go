// flags: -clone
// single: ../../inventory.go
package main

// testdata/translate/inventory.go split into packages shop and catalog
// (M35 T5): the module translation must print what the single-package
// translation prints.

import (
	"fmt"
	"sort"
	"strings"

	"example.com/inventory/catalog"
	"example.com/inventory/shop"
)

func summary(o ref[shop.Order]) string {
	parts := []string{}
	for _i4 := range o.Lines {
		l := &o.Lines[_i4]
		parts = append(parts, fmt.Sprintf("%dx%s", l.Qty, l.Name))
	}
	sort.Strings(mut(parts[:]))
	return fmt.Sprintf("order %d: %s = %v", o.ID, strings.Join(parts[:], &", "), o.Total())
}

func main() {
	cat := catalog.Load()
	o := &shop.Order{ID: 7, Notes: map[string]string{}}
	o.Add(clone(cat["A1"]), 3)
	o.Add(clone(cat["C3"]), 1)
	o.Add(clone(cat["A1"]), 2)
	o.Add(clone(cat["B2"]), 1)
	o.Notes["gift"] = "yes"
	fmt.Println(summary(&*o))
	fmt.Println(o.Tagged(&"red"), o.Tagged(&"bakery"), len(o.Notes))
	best := 0
	_t1 := o.Lines[1:]
	for i := range _t1 {
		l := &_t1[i]
		if l.Total() > o.Lines[best].Total() {
			best = i + 1
		}
	}
	fmt.Println("biggest:", o.Lines[best].Name, o.Lines[best].Total())
}
