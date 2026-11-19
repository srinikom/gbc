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

func summary(o *shop.Order) string {
	parts := []string{}
	for _, l := range o.Lines {
		parts = append(parts, fmt.Sprintf("%dx%s", l.Qty, l.Name))
	}
	sort.Strings(parts)
	return fmt.Sprintf("order %d: %s = %v", o.ID, strings.Join(parts, ", "), o.Total())
}

func main() {
	cat := catalog.Load()
	o := &shop.Order{ID: 7, Notes: map[string]string{}}
	o.Add(cat["A1"], 3)
	o.Add(cat["C3"], 1)
	o.Add(cat["A1"], 2)
	o.Add(cat["B2"], 1)
	o.Notes["gift"] = "yes"
	fmt.Println(summary(o))
	fmt.Println(o.Tagged("red"), o.Tagged("bakery"), len(o.Notes))
	best := 0
	for i, l := range o.Lines[1:] {
		if l.Total() > o.Lines[best].Total() {
			best = i + 1
		}
	}
	fmt.Println("biggest:", o.Lines[best].Name, o.Lines[best].Total())
}
