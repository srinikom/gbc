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

func (l ref[Line] /*gbc:value*/) Total() Money { return l.Price * Money(l.Qty) }

type Order struct {
	ID    int
	Lines []Line
	Notes map[string]string
}

func (o mut[Order]) Add(it Item, qty int) {
	for i := range o.Lines {
		if o.Lines[i].SKU == it.SKU {
			o.Lines[i].Qty += qty
			return
		}
	}
	o.Lines = append(o.Lines, Line{Item: it, Qty: qty})
}

func (o ref[Order]) Total() Money {
	var t Money
	for _i := range o.Lines {
		l := &o.Lines[_i]
		t += l.Total()
	}
	return t
}

func (o ref[Order]) Tagged(tag ref[string]) []string {
	var out []string
	for _i2 := range o.Lines {
		l := &o.Lines[_i2]
		for _i3 := range l.Tags {
			t := &l.Tags[_i3]
			if (*t) == (*tag) {
				out = append(out, clone(l.Name))
				break
			}
		}
	}
	return out
}
