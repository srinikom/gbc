// Package shop holds testdata/translate/inventory.go's order types,
// split out of main (M35 T5).
package shop

import "fmt"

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
