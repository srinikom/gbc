// flags: -clone
package main

import (
	"fmt"
	"sort"
	"strings"
)

type Money int64

func (m Money) String() string { return fmt.Sprintf("$%d.%02d", m/100, m%100) }

type Item struct {
	SKU   string
	Name  string
	Price Money
	Tags  []string
}

type Line struct {
	Item
	Qty int
}

func (l Line) Total() Money { return l.Price * Money(l.Qty) }

type Order struct {
	ID    int
	Lines []Line
	Notes map[string]string
}

func (o *Order) Add(it Item, qty int) {
	for i := range o.Lines {
		if o.Lines[i].SKU == it.SKU {
			o.Lines[i].Qty += qty
			return
		}
	}
	o.Lines = append(o.Lines, Line{Item: it, Qty: qty})
}

func (o *Order) Total() Money {
	var t Money
	for _, l := range o.Lines {
		t += l.Total()
	}
	return t
}

func (o *Order) Tagged(tag string) []string {
	var out []string
	for _, l := range o.Lines {
		for _, t := range l.Tags {
			if t == tag {
				out = append(out, l.Name)
				break
			}
		}
	}
	return out
}

func catalog() map[string]Item {
	return map[string]Item{
		"A1": {SKU: "A1", Name: "apple", Price: 50, Tags: []string{"fruit", "red"}},
		"B2": {SKU: "B2", Name: "bread", Price: 325, Tags: []string{"bakery"}},
		"C3": {SKU: "C3", Name: "cherry", Price: 1299, Tags: []string{"fruit", "red", "seasonal"}},
	}
}

func summary(o *Order) string {
	parts := []string{}
	for _, l := range o.Lines {
		parts = append(parts, fmt.Sprintf("%dx%s", l.Qty, l.Name))
	}
	sort.Strings(parts)
	return fmt.Sprintf("order %d: %s = %v", o.ID, strings.Join(parts, ", "), o.Total())
}

func main() {
	cat := catalog()
	o := &Order{ID: 7, Notes: map[string]string{}}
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
